package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	corestorage "mediater/internal/core/storage"
	"mediater/internal/sceniter/optimize"
)

type memSettings map[string]json.RawMessage

func (m memSettings) GetSetting(_ context.Context, key string) (json.RawMessage, error) {
	v, ok := m[key]
	if !ok {
		return nil, corestorage.ErrNotFound
	}
	return v, nil
}

func (m memSettings) SetSetting(_ context.Context, key string, value json.RawMessage) error {
	m[key] = value
	return nil
}

// Rozvrh fronty: bez záznamu vypnuto a 00:00–06:00, neplatný čas se
// odmítne, uložený se načte a hned platí.
func TestQueueSettings(t *testing.T) {
	ctx := context.Background()
	st := memSettings{}
	sched, err := LoadQueueSchedule(ctx, st)
	if err != nil || sched != optimize.DefaultSchedule() || sched.Enabled {
		t.Fatalf("výchozí rozvrh: %+v %v", sched, err)
	}

	queue := optimize.NewRunner(optimize.QueueConfig{}, nil, nil, nil)
	opt := NewOptimization(nil).WithQueue(queue, nil).WithSettings(st)
	for _, bad := range []QueueSettings{{WindowStart: "25:00", WindowEnd: "06:00"}, {WindowStart: "22:00"}, {WindowStart: "1:5x", WindowEnd: "2:00"}} {
		if _, err := opt.SaveQueueSettings(ctx, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: čekal jsem ErrInvalid, je %v", bad, err)
		}
	}
	out, err := opt.SaveQueueSettings(ctx, QueueSettings{Enabled: true, WindowStart: "22:30", WindowEnd: "5:00"})
	if err != nil {
		t.Fatal(err)
	}
	if out.WindowStart != "22:30" || out.WindowEnd != "05:00" {
		t.Fatalf("normalizace: %+v", out)
	}
	want := optimize.Schedule{Enabled: true, WindowStart: 22*60 + 30, WindowEnd: 5 * 60}
	if got := queue.Schedule(); got != want {
		t.Fatalf("fronta: %+v", got)
	}
	if got, err := LoadQueueSchedule(ctx, st); err != nil || got != want {
		t.Fatalf("načtení: %+v %v", got, err)
	}
	if st := queue.Status(); st.Window != "22:30-05:00" || st.WindowStart != "22:30" || !st.Enabled {
		t.Fatalf("stav: %+v", st)
	}
}
