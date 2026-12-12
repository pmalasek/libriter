package service

import (
	"testing"
	"testing/fstest"
	"time"
)

func TestDockerResources(t *testing.T) {
	files := fstest.MapFS{
		"proc/meminfo":                 {Data: []byte("MemTotal: 8192 kB\nMemAvailable: 100 kB\n")},
		"sys/fs/cgroup/cpu.max":        {Data: []byte("150000 100000\n")},
		"sys/fs/cgroup/cpu.stat":       {Data: []byte("usage_usec 5500000\n")},
		"sys/fs/cgroup/memory.max":     {Data: []byte("2000000\n")},
		"sys/fs/cgroup/memory.current": {Data: []byte("1500000\n")},
		"sys/fs/cgroup/memory.stat":    {Data: []byte("inactive_file 500000\n")},
		"proc/net/dev":                 {Data: []byte("lo: 9999 0 0 0 0 0 0 0 9999\n eth0: 110 0 0 0 0 0 0 0 200\n eth1: 20 0 0 0 0 0 0 0 40\n")},
	}
	cur := readCounters(files, true, 8)
	prev := counters{at: cur.at.Add(-4 * time.Second), cpu: 2500000, cpuOK: true, netOK: true, rx: 10, tx: 40}
	m := new(ResourceMonitor)
	p := m.add(prev, cur)
	if p.CPU == nil || *p.CPU != 50 || p.Memory == nil || *p.Memory != 1000000 || cur.limit != 2000000 ||
		p.Received == nil || *p.Received != 30 || p.Sent == nil || *p.Sent != 50 {
		t.Fatalf("vzorek %+v, čítače %+v", p, cur)
	}
	prev.cpu = cur.cpu + 1
	prev.rx = cur.rx + 1
	if p := m.add(prev, cur); p.CPU != nil || p.Received != nil || p.Sent != nil {
		t.Fatal("reset čítačů není měření")
	}
	delete(files, "sys/fs/cgroup/memory.current")
	if readCounters(files, true, 8).memory != nil {
		t.Fatal("kontejner nesmí přebrat paměť hostitele")
	}
}

func TestHostResources(t *testing.T) {
	files := fstest.MapFS{
		"proc/meminfo": {Data: []byte("MemTotal: 4096 kB\nMemAvailable: 1024 kB\n")},
		"proc/stat":    {Data: []byte("cpu  10 5 5 60 15 0 5 0 3 2\n")},
	}
	cur := readCounters(files, false, 8)
	m := new(ResourceMonitor)
	prev := counters{at: cur.at.Add(-5 * time.Second), cpuOK: true}
	for range 70 {
		m.add(prev, cur)
	}
	h, err := m.History(t.Context(), "live", time.Time{})
	if err != nil || len(h.Samples) != 61 {
		t.Fatalf("historie: %d %v", len(h.Samples), err)
	}
	p := h.Samples[0]
	if p.CPU == nil || *p.CPU != 25 || p.Memory == nil || *p.Memory != 3072*1024 || p.Received != nil {
		t.Fatalf("vzorek %+v", p)
	}
	if _, err := m.History(t.Context(), "bad", time.Time{}); err != ErrInvalid {
		t.Fatal("neznámé období")
	}
	if _, err := m.History(t.Context(), "today", time.Now().Add(-30*time.Hour)); err != ErrInvalid {
		t.Fatal("začátek dne mimo rozsah")
	}
}
