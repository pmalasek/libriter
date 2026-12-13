package optimize

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Hromadná akce (obnova, smazání originálů, zrušení… u stovek úloh) běží na
// pozadí: obnova přesouvá soubory a znovu je zkoumá, jeden požadavek by
// nestihl časový limit serveru. Naráz běží jedna dávka; zastavit ji jde mezi
// položkami (rozpracovaná položka se dokončí). Stav poslední dávky zůstává
// vidět, dokud nezačne další.

// ErrBulkRunning: jiná hromadná akce ještě běží.
var ErrBulkRunning = errors.New("hromadná akce už běží")

// maxBulkErrors: kolik chyb si dávka pamatuje (počet chyb je úplný).
const maxBulkErrors = 20

// BulkError je položka dávky, která selhala.
type BulkError struct {
	JobID uuid.UUID `json:"job_id"`
	Title string    `json:"title"`
	Error string    `json:"error"`
}

// BulkStatus je stav hromadné akce.
type BulkStatus struct {
	Action string `json:"action"`
	Total  int    `json:"total"`
	// Done: provedené položky; Skipped: úloha už nebyla ve stavu, kdy akce
	// jde (např. mezitím dokončená); Failed: chyba (prvních maxBulkErrors
	// v Errors).
	Done      int         `json:"done"`
	Skipped   int         `json:"skipped"`
	Failed    int         `json:"failed"`
	Errors    []BulkError `json:"errors"`
	Running   bool        `json:"running"`
	Cancelled bool        `json:"cancelled"`
	StartedAt time.Time   `json:"started_at"`
	// FinishedAt chybí, dokud dávka běží.
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

func (b *BulkStatus) copy() *BulkStatus {
	c := *b
	c.Errors = append([]BulkError{}, b.Errors...)
	return &c
}

// Bulk spustí hromadnou akci action nad úlohami ids; do provede akci u jedné
// úlohy. ErrBulkRunning, když jiná dávka ještě běží.
func (r *Runner) Bulk(action string, ids []uuid.UUID, do func(context.Context, uuid.UUID) error) error {
	r.mu.Lock()
	if r.bulk != nil && r.bulk.Running {
		r.mu.Unlock()
		return ErrBulkRunning
	}
	ctx, cancel := context.WithCancel(r.base)
	st := &BulkStatus{Action: action, Total: len(ids), Errors: []BulkError{}, Running: true, StartedAt: r.now()}
	r.bulk, r.bulkCancel = st, cancel
	r.mu.Unlock()
	r.log.Info("hromadná akce začíná", "akce", action, "úloh", len(ids))
	go r.runBulk(ctx, cancel, st, ids, do)
	return nil
}

func (r *Runner) runBulk(ctx context.Context, cancel context.CancelFunc, st *BulkStatus, ids []uuid.UUID,
	do func(context.Context, uuid.UUID) error) {
	defer cancel()
	for _, id := range ids {
		if ctx.Err() != nil {
			break
		}
		// Rozpracovanou položku (přesun souborů) zastavení nepřeruší.
		err := do(context.WithoutCancel(ctx), id)
		var title string
		if err != nil && !errors.Is(err, ErrState) {
			if j, gerr := r.store.GetOptimizeJob(context.WithoutCancel(ctx), id); gerr == nil {
				title = j.Title
			}
			r.log.Warn("hromadná akce: položka selhala", "akce", st.Action, "job", id, "err", err)
		}
		r.mu.Lock()
		switch {
		case err == nil:
			st.Done++
		case errors.Is(err, ErrState):
			st.Skipped++
		default:
			st.Failed++
			if len(st.Errors) < maxBulkErrors {
				st.Errors = append(st.Errors, BulkError{JobID: id, Title: title, Error: err.Error()})
			}
		}
		r.mu.Unlock()
	}
	now := r.now()
	r.mu.Lock()
	st.Running, st.Cancelled, st.FinishedAt = false, ctx.Err() != nil, &now
	r.mu.Unlock()
	r.log.Info("hromadná akce skončila", "akce", st.Action, "hotovo", st.Done, "přeskočeno", st.Skipped,
		"chyby", st.Failed, "zastavena", st.Cancelled)
	r.Kick()
}

// CancelBulk zastaví běžící hromadnou akci po rozpracované položce.
// false, když žádná neběží.
func (r *Runner) CancelBulk() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.bulk == nil || !r.bulk.Running {
		return false
	}
	r.bulkCancel()
	return true
}

// BulkStatus vrátí stav poslední hromadné akce (nil = zatím žádná).
func (r *Runner) BulkStatus() *BulkStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.bulk == nil {
		return nil
	}
	return r.bulk.copy()
}
