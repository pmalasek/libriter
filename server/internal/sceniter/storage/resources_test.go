package storage_test

import (
	"testing"
	"time"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/storage"
)

func TestResourceHistory(t *testing.T) {
	e := newAspectEnv(t)
	ctx := t.Context()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	save := func(d time.Duration, scope string, points ...model.ResourceSample) {
		t.Helper()
		for i := range points {
			points[i].At = start.Add(d).UnixMilli()
		}
		if err := e.store.SaveResourceMinute(ctx, scope, points); err != nil {
			t.Fatal(err)
		}
	}
	save(0, "host", model.ResourceSample{CPU: new(100.0)})
	save(0, "container", model.ResourceSample{CPU: new(10.0), Memory: new(5.0)}, model.ResourceSample{CPU: new(20.0)})
	save(time.Minute, "container", model.ResourceSample{CPU: new(60.0), Memory: new(15.0), Received: new(0.0), Sent: new(35.0)})
	save(5*time.Minute, "container", model.ResourceSample{Memory: new(20.0)})
	save(time.Hour, "container", model.ResourceSample{CPU: new(90.0)})
	save(3*time.Hour, "container", model.ResourceSample{CPU: new(80.0)})
	store := storage.New(e.conn)
	read := func(step time.Duration) []model.ResourceSample {
		t.Helper()
		rows, err := store.ResourceAverages(ctx, "container", step, start, start.Add(366*24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	for step, want := range map[time.Duration]int{storage.TodayStep: 4, storage.WeekStep: 3, storage.MonthStep: 2, storage.YearStep: 1} {
		if got := len(read(step)); got != want {
			t.Fatalf("%v: %d bodů, chci %d", step, got, want)
		}
	}
	rows := read(storage.TodayStep)
	p := rows[0]
	if p.At != start.UnixMilli() || *p.CPU != 30 || *p.Memory != 10 || *p.Received != 0 || *p.Sent != 35 || rows[1].CPU != nil {
		t.Fatalf("chybné průměry: %+v", rows)
	}
	save(365*24*time.Hour, "container", model.ResourceSample{CPU: new(42.0)})
	for _, step := range []time.Duration{storage.TodayStep, storage.WeekStep, storage.MonthStep, storage.YearStep} {
		if got := read(step); len(got) != 1 || *got[0].CPU != 42 {
			t.Fatalf("expirace %v: %+v", step, got)
		}
	}
}
