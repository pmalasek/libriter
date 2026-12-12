package service

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/storage"
)

const sampleInterval = 5 * time.Second
const historySize = int(5*time.Minute/sampleInterval) + 1

type ResourceHistory struct {
	From        int64                  `json:"from"`
	To          int64                  `json:"to"`
	Step        int64                  `json:"step"`
	Scope       string                 `json:"scope"`
	MemoryTotal uint64                 `json:"memory_total,omitempty"`
	Samples     []model.ResourceSample `json:"samples"`
}

type ResourceMonitor struct {
	mu      sync.Mutex
	history ResourceHistory
	store   *storage.Store
}

// Jeden vzorkovač pro všechny správce, bez dotazů na knihovnu nebo Docker API.
func NewResourceMonitor(ctx context.Context, store *storage.Store) *ResourceMonitor {
	m := &ResourceMonitor{store: store, history: ResourceHistory{Scope: "unavailable", Samples: []model.ResourceSample{}}}
	if runtime.GOOS != "linux" {
		return m
	}
	root := os.DirFS("/")
	container := exists(root, ".dockerenv") || exists(root, "run/.containerenv")
	m.history.Scope = "host"
	if container {
		m.history.Scope = "container"
	}
	read := func() counters { return readCounters(root, container, runtime.NumCPU()) }
	prev := read()
	m.add(counters{}, prev)
	go func() {
		ticker := time.NewTicker(sampleInterval)
		defer ticker.Stop()
		// Jedna transakce za minutu, první platné měření uložíme hned.
		var minute []model.ResourceSample
		flush := func(ctx context.Context) {
			if err := store.SaveResourceMinute(ctx, m.history.Scope, minute); err != nil {
				slog.Warn("uložení vytížení serveru", "err", err)
			}
			minute = minute[:0]
		}
		first := true
		for {
			select {
			case <-ctx.Done():
				closing, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				flush(closing)
				cancel()
				return
			case <-ticker.C:
				cur := read()
				if len(minute) > 0 && minute[0].At/60000 != cur.at.UnixMilli()/60000 {
					flush(ctx)
				}
				minute = append(minute, m.add(prev, cur))
				if first {
					flush(ctx)
					first = false
				}
				prev = cur
			}
		}
	}()
	return m
}

// History vrací pět minut živých dat nebo průměry za zvolené období.
// Půlnoc posílá klient kvůli časovému pásmu a přechodům na letní čas.
func (m *ResourceMonitor) History(ctx context.Context, period string, midnight time.Time) (ResourceHistory, error) {
	if m == nil {
		return ResourceHistory{Scope: "unavailable", Samples: []model.ResourceSample{}}, nil
	}
	m.mu.Lock()
	h := m.history
	if period == "" || period == "live" {
		h.Samples = slices.Clone(h.Samples)
	}
	m.mu.Unlock()
	now := time.Now()
	var step, span time.Duration
	switch period {
	case "", "live":
		if n := len(h.Samples); n > 0 {
			now = time.UnixMilli(h.Samples[n-1].At)
		}
		h.From, h.To, h.Step = now.Add(-5*time.Minute).UnixMilli(), now.UnixMilli(), sampleInterval.Milliseconds()
		return h, nil
	case "today":
		if midnight.IsZero() {
			midnight = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
		}
		if midnight.After(now) || now.Sub(midnight) > 26*time.Hour {
			return ResourceHistory{}, ErrInvalid
		}
		step, span = storage.TodayStep, now.Sub(midnight)
	case "week":
		step, span = storage.WeekStep, 7*24*time.Hour
	case "month":
		step, span = storage.MonthStep, 30*24*time.Hour
	case "year":
		step, span = storage.YearStep, 365*24*time.Hour
	default:
		return ResourceHistory{}, ErrInvalid
	}
	start := now.Add(-span).Truncate(step)
	if period != "today" {
		start = start.Add(step)
	}
	h.From, h.To, h.Step = start.UnixMilli(), now.UnixMilli(), step.Milliseconds()
	var err error
	h.Samples, err = m.store.ResourceAverages(ctx, h.Scope, step, start, now)
	return h, err
}

type counters struct {
	at         time.Time
	cpu, total uint64 // CPU v µs (cgroup), nebo obsazené a celkové tiky systému
	cores      float64
	cpuOK      bool
	memory     *float64
	limit      uint64
	rx, tx     uint64
	netOK      bool
}

func (m *ResourceMonitor) add(prev, cur counters) model.ResourceSample {
	s := model.ResourceSample{At: cur.at.UnixMilli(), Memory: cur.memory}
	seconds := cur.at.Sub(prev.at).Seconds()
	if seconds > 0 && cur.cpuOK && prev.cpuOK && cur.cpu >= prev.cpu {
		var capacity float64
		if cur.cores > 0 {
			capacity = seconds * 1e6 * cur.cores
		} else if cur.total > prev.total {
			capacity = float64(cur.total - prev.total)
		}
		if capacity > 0 {
			s.CPU = new(min(100.0, 100*float64(cur.cpu-prev.cpu)/capacity))
		}
	}
	if seconds > 0 && prev.netOK && cur.netOK && cur.rx >= prev.rx && cur.tx >= prev.tx {
		s.Received = new(float64(cur.rx-prev.rx) / seconds)
		s.Sent = new(float64(cur.tx-prev.tx) / seconds)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.history.MemoryTotal = cur.limit
	points := m.history.Samples
	if len(points) == historySize {
		copy(points, points[1:])
		points = points[:historySize-1]
	}
	m.history.Samples = append(points, s)
	return s
}

func exists(root fs.FS, name string) bool {
	_, err := fs.Stat(root, name)
	return err == nil
}

func readCounters(root fs.FS, container bool, cpus int) counters {
	read := func(name string) string {
		b, _ := fs.ReadFile(root, name)
		return string(b)
	}
	c := counters{at: time.Now()}
	mem := read("proc/meminfo")
	total, _ := field(mem, "MemTotal:")
	c.limit = total * 1024
	if container {
		// Docker s cgroup v2 a vlastním jmenným prostorem cgroup. Do spotřeby
		// patří i ffmpeg a další potomci, nikoli neaktivní souborová cache.
		const dir = "sys/fs/cgroup/"
		c.cpu, c.cpuOK = field(read(dir+"cpu.stat"), "usage_usec")
		c.cores = float64(cpus)
		if quota := strings.Fields(read(dir + "cpu.max")); len(quota) == 2 {
			q, _ := strconv.ParseUint(quota[0], 10, 64)
			p, _ := strconv.ParseUint(quota[1], 10, 64)
			if q > 0 && p > 0 {
				c.cores = min(c.cores, float64(q)/float64(p))
			}
		}
		limit, _ := strconv.ParseUint(strings.TrimSpace(read(dir+"memory.max")), 10, 64)
		if limit > 0 && (c.limit == 0 || limit < c.limit) {
			c.limit = limit
		}
		if used, err := strconv.ParseUint(strings.TrimSpace(read(dir+"memory.current")), 10, 64); err == nil {
			cache, _ := field(read(dir+"memory.stat"), "inactive_file")
			c.memory = new(float64(used - min(used, cache)))
		}
	} else {
		if available, ok := field(mem, "MemAvailable:"); ok && total > 0 && available <= total {
			c.memory = new(float64((total - available) * 1024))
		}
		line, _, _ := strings.Cut(read("proc/stat"), "\n")
		if f := strings.Fields(line); len(f) >= 9 && f[0] == "cpu" {
			c.cpuOK = true
			// guest a guest_nice jsou už zahrnuté v user a nice.
			for i, v := range f[1:9] {
				n, err := strconv.ParseUint(v, 10, 64)
				if err != nil {
					c.cpuOK = false
					break
				}
				c.total += n
				if i != 3 && i != 4 { // vynecháme idle a iowait
					c.cpu += n
				}
			}
		}
	}
	for line := range strings.Lines(read("proc/net/dev")) {
		name, data, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(name) == "lo" {
			continue
		}
		f := strings.Fields(data)
		if len(f) < 9 {
			continue
		}
		rx, e1 := strconv.ParseUint(f[0], 10, 64)
		tx, e2 := strconv.ParseUint(f[8], 10, 64)
		if e1 == nil && e2 == nil {
			c.rx += rx
			c.tx += tx
			c.netOK = true
		}
	}
	return c
}

func field(text, key string) (uint64, bool) {
	for line := range strings.Lines(text) {
		if !strings.HasPrefix(line, key) {
			continue
		}
		if f := strings.Fields(line); len(f) >= 2 && f[0] == key {
			n, err := strconv.ParseUint(f[1], 10, 64)
			return n, err == nil
		}
	}
	return 0, false
}
