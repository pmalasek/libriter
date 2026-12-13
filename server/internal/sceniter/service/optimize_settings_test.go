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

// Rozvrh fronty: bez záznamu vypnuto a každý den 00:00–06:00, neplatný
// rozvrh se odmítne, uložený se načte a hned platí; starší tvar s jedním
// oknem platí pro všechny dny.
func TestQueueSettings(t *testing.T) {
	ctx := context.Background()
	st := memSettings{}
	sched, err := LoadQueueSchedule(ctx, st)
	if err != nil || sched != optimize.DefaultSchedule() || sched.Enabled {
		t.Fatalf("výchozí rozvrh: %+v %v", sched, err)
	}

	week := func(d optimize.DayStatus) []optimize.DayStatus {
		out := make([]optimize.DayStatus, 7)
		for i := range out {
			out[i] = d
		}
		return out
	}
	queue := optimize.NewRunner(optimize.QueueConfig{}, nil, nil, nil)
	opt := NewOptimization(nil).WithQueue(queue, nil).WithSettings(st)
	for _, bad := range []QueueSettings{
		{Days: week(optimize.DayStatus{On: true, Start: "25:00", End: "06:00"})},
		{Days: week(optimize.DayStatus{On: true, Start: "1:5x", End: "2:00"})},
		{Days: week(optimize.DayStatus{On: true, Start: "22:00", End: "06:00"})[:5]},
		{},
	} {
		if _, err := opt.SaveQueueSettings(ctx, bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: čekal jsem ErrInvalid, je %v", bad, err)
		}
	}
	// Všední dny 22:30–5:00, sobota a neděle celý den.
	days := week(optimize.DayStatus{On: true, Start: "22:30", End: "5:00"})
	days[5] = optimize.DayStatus{On: true, Start: "00:00", End: "00:00"}
	days[6] = optimize.DayStatus{On: true, Start: "00:00", End: "24:00"}
	out, err := opt.SaveQueueSettings(ctx, QueueSettings{Enabled: true, Days: days})
	if err != nil {
		t.Fatal(err)
	}
	if out.Days[0].Start != "22:30" || out.Days[0].End != "05:00" || out.Days[6].End != "00:00" {
		t.Fatalf("normalizace: %+v", out.Days)
	}
	want := optimize.Schedule{Enabled: true, Days: optimize.EveryDay(22*60+30, 5*60)}
	want.Days[5], want.Days[6] = optimize.DayWindow{On: true}, optimize.DayWindow{On: true}
	if got := queue.Schedule(); got != want {
		t.Fatalf("fronta: %+v", got)
	}
	if got, err := LoadQueueSchedule(ctx, st); err != nil || got != want {
		t.Fatalf("načtení: %+v %v", got, err)
	}
	if st := queue.Status(); len(st.Days) != 7 || st.Days[0].Start != "22:30" || !st.Enabled {
		t.Fatalf("stav: %+v", st)
	}

	// Starší uložený tvar.
	st[SettingOptimizeQueue] = json.RawMessage(`{"enabled":true,"window_start":"01:00","window_end":"04:00"}`)
	if got, err := LoadQueueSchedule(ctx, st); err != nil || got != (optimize.Schedule{Enabled: true, Days: optimize.EveryDay(60, 240)}) {
		t.Fatalf("starší tvar: %+v %v", got, err)
	}
}
