package storage

import (
	"context"
	"time"

	"mediater/internal/sceniter/model"
)

// Při zápisu se udržují všechny čtyři řady. I roční přehled tak čte
// nanejvýš 365 řádků a na jediném spojení nezdržuje přehrávání.
const (
	TodayStep = 5 * time.Minute
	WeekStep  = time.Hour
	MonthStep = 3 * time.Hour
	YearStep  = 24 * time.Hour
)

func (s *Store) SaveResourceMinute(ctx context.Context, scope string, samples []model.ResourceSample) error {
	if len(samples) == 0 {
		return nil
	}
	at := time.UnixMilli(samples[0].At)
	var cpu, mem, rx, tx float64
	var nc, nm, nn int
	for _, p := range samples {
		if p.CPU != nil {
			cpu += *p.CPU
			nc++
		}
		if p.Memory != nil {
			mem += *p.Memory
			nm++
		}
		if p.Received != nil && p.Sent != nil {
			rx += *p.Received
			tx += *p.Sent
			nn++
		}
	}
	if nc+nm+nn == 0 {
		return nil
	}
	txn, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer txn.Rollback()
	for _, series := range []struct{ step, keep time.Duration }{
		{TodayStep, 26 * time.Hour}, {WeekStep, 7 * 24 * time.Hour},
		{MonthStep, 30 * 24 * time.Hour}, {YearStep, 365 * 24 * time.Hour},
	} {
		step := int64(series.step / time.Second)
		bucket := at.Truncate(series.step)
		_, err = txn.ExecContext(ctx, `
			INSERT INTO sc_resource_history (scope, step, bucket, cpu, cpu_n, memory, memory_n, rx, tx, net_n)
			VALUES (?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(scope,step,bucket) DO UPDATE SET
				cpu=cpu+excluded.cpu, cpu_n=cpu_n+excluded.cpu_n,
				memory=memory+excluded.memory, memory_n=memory_n+excluded.memory_n,
				rx=rx+excluded.rx, tx=tx+excluded.tx, net_n=net_n+excluded.net_n`,
			scope, step, bucket.Unix(), cpu, nc, mem, nm, rx, tx, nn)
		if err != nil {
			return err
		}
		if _, err = txn.ExecContext(ctx, `DELETE FROM sc_resource_history WHERE scope=? AND step=? AND bucket<=?`,
			scope, step, bucket.Add(-series.keep).Unix()); err != nil {
			return err
		}
	}
	return txn.Commit()
}

func (s *Store) ResourceAverages(ctx context.Context, scope string, step time.Duration, from, to time.Time) ([]model.ResourceSample, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT bucket*1000, cpu/NULLIF(cpu_n,0), memory/NULLIF(memory_n,0), rx/NULLIF(net_n,0), tx/NULLIF(net_n,0)
		FROM sc_resource_history WHERE scope=? AND step=? AND bucket BETWEEN ? AND ? ORDER BY bucket`,
		scope, int64(step/time.Second), from.Unix(), to.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []model.ResourceSample{}
	for rows.Next() {
		var p model.ResourceSample
		if err := rows.Scan(&p.At, &p.CPU, &p.Memory, &p.Received, &p.Sent); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}
