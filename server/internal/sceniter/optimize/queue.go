package optimize

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/scanner"
	"mediater/internal/sceniter/storage"
	"mediater/internal/sceniter/stream"
)

// QueueConfig je technické nastavení fronty převodů (OPTIMIZE_* v env).
type QueueConfig struct {
	// Nice je priorita procesu ffmpeg (0–19).
	Nice int
	// Threads omezuje vlákna ffmpeg (0 = podle ffmpeg).
	Threads int
	// MaxLoad > 0: převod stojí, když průměrná zátěž za minutu na jádro
	// přesáhne tuto hodnotu.
	MaxLoad float64
}

// Schedule je rozvrh fronty z administrace (nastavení sceniter.optimize_queue).
type Schedule struct {
	// Enabled: fronta převádí a vyměňuje soubory. Vypnutá jen přijímá úlohy
	// (vynucené úlohy převede i tak).
	Enabled bool
	// Days jsou okna převodů podle dne v týdnu, 0 = pondělí.
	Days [7]DayWindow
}

// DayWindow je okno převodů jednoho dne v týdnu (místní čas).
type DayWindow struct {
	// On: ten den se převádí.
	On bool
	// Start a End jsou minuty od půlnoci; stejné = celý den. Konec před
	// začátkem = okno přes půlnoc, které patří ke dni svého začátku.
	Start, End int
}

// EveryDay vrátí stejné okno pro všech sedm dní.
func EveryDay(start, end int) [7]DayWindow {
	var d [7]DayWindow
	for i := range d {
		d[i] = DayWindow{On: true, Start: start, End: end}
	}
	return d
}

// DefaultSchedule: vypnutá fronta, každý den 00:00–06:00.
func DefaultSchedule() Schedule { return Schedule{Days: EveryDay(0, 6*60)} }

// weekday vrátí den v týdnu s pondělím jako 0.
func weekday(t time.Time) int { return (int(t.Weekday()) + 6) % 7 }

// Allows řekne, jestli rozvrh v čase t dovoluje převádět: okno dne t, nebo
// okno předchozího dne, které přechází přes půlnoc.
func (s Schedule) Allows(t time.Time) bool {
	m := t.Hour()*60 + t.Minute()
	d := s.Days[weekday(t)]
	if d.On {
		switch {
		case d.Start == d.End:
			return true
		case d.Start < d.End:
			if m >= d.Start && m < d.End {
				return true
			}
		default:
			if m >= d.Start {
				return true
			}
		}
	}
	y := s.Days[(weekday(t)+6)%7]
	return y.On && y.Start > y.End && m < y.End
}

// Never: žádný den se nepřevádí.
func (s Schedule) Never() bool {
	for _, d := range s.Days {
		if d.On {
			return false
		}
	}
	return true
}

// Anytime: každý den celý den.
func (s Schedule) Anytime() bool {
	for _, d := range s.Days {
		if !d.On || d.Start != d.End {
			return false
		}
	}
	return true
}

// AvailableUntil spočítá, kdy rozvrh od času from poskytne seconds sekund
// převodu (krok 5 minut, nejvýš rok dopředu). ok = false, když to nestihne.
func (s Schedule) AvailableUntil(from time.Time, seconds float64) (time.Time, bool) {
	const step = 5 * time.Minute
	t := from
	left := seconds
	for end := from.AddDate(1, 0, 0); t.Before(end); t = t.Add(step) {
		if left <= 0 {
			return t, true
		}
		if s.Allows(t) {
			left -= step.Seconds()
		}
	}
	return time.Time{}, false
}

// FormatClock zapíše minuty od půlnoci jako HH:MM.
func FormatClock(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }

// ParseClock přečte čas "HH:MM" (0:00–24:00) jako minuty od půlnoci.
func ParseClock(s string) (int, error) { return parseClock(s) }

func parseClock(s string) (int, error) {
	h, m, ok := strings.Cut(strings.TrimSpace(s), ":")
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if !ok || err1 != nil || err2 != nil || hh < 0 || hh > 24 || mm < 0 || mm > 59 || hh*60+mm > 24*60 {
		return 0, fmt.Errorf("čas %q není ve tvaru HH:MM", s)
	}
	return hh*60 + mm, nil
}

// Files je práce se soubory knihovny (scanner.Scanner).
type Files interface {
	Abs(rel string) string
	Writable(rel string) error
	ReplaceFile(ctx context.Context, req scanner.ReplaceRequest) error
	RestoreFile(ctx context.Context, req scanner.RestoreRequest) error
	RollBack(moves []storage.FileMove) error
	RemoveOriginals(rels []string) error
}

// Streams jsou živé převody pro přehrávání (stream.Manager).
type Streams interface {
	MediaSessions(mediaID uuid.UUID) int
	StopMedia(mediaID uuid.UUID)
	LiveTranscodes() int
}

// Důvody, proč fronta stojí (Status.Hold).
const (
	HoldDisabled = "disabled"  // fronta vypnutá v administraci
	HoldWindow   = "window"    // mimo okno převodů
	HoldLive     = "live"      // běží živý převod obrazu
	HoldLoad     = "load"      // vysoká zátěž
	HoldNoFFmpeg = "no_ffmpeg" // server nemá ffmpeg
	HoldNone     = ""
)

// Status je stav fronty pro administraci.
type Status struct {
	Enabled bool `json:"enabled"`
	// Days: okna podle dne v týdnu (0 = pondělí).
	Days        []DayStatus `json:"days"`
	Hold        string      `json:"hold"`
	Current     *uuid.UUID  `json:"current,omitempty"`
	Suspended   bool        `json:"suspended"`
	WaitingPlay []string    `json:"waiting_play"` // úlohy připravené k výměně, soubor se přehrává
	// Bulk je poslední hromadná akce (nil = zatím žádná).
	Bulk *BulkStatus `json:"bulk,omitempty"`
}

// Runner provádí úlohy fronty: jednu naráz, s nízkou prioritou, v nočním
// okně a jen když server zrovna živě nepřevádí obraz.
type Runner struct {
	cfg     QueueConfig
	store   *storage.Store
	files   Files
	streams Streams
	ffmpeg  string
	ffprobe string
	log     *slog.Logger
	now     func() time.Time
	// playingFor: jak dlouho po posledním uložení pozice se soubor bere
	// jako přehrávaný.
	playingFor time.Duration

	wake chan struct{}

	// OnChange se zavolá po výměně nebo obnově souboru (knihovna se změnila).
	// Nastavit před Start.
	OnChange func()

	mu      sync.Mutex
	sched   Schedule
	cur     *active
	hold    string
	waiting []string
	// base: kontext běhu serveru (Start) – hromadné akce přežijí požadavek,
	// který je spustil.
	base       context.Context
	bulk       *BulkStatus
	bulkCancel context.CancelFunc
}

type active struct {
	job       uuid.UUID
	proc      *os.Process
	cancel    context.CancelFunc
	suspended bool
	// forced: úlohu správce spustil ručně (mimo okno i při vypnuté frontě).
	forced bool
	// stopped: převod ukončil správce (pozastavení nebo zrušení) – stav
	// úlohy už nastavil, výsledek se zahodí.
	stopped bool
}

// NewRunner vytvoří frontu. files a streams mohou být nil (bez knihovny).
func NewRunner(cfg QueueConfig, store *storage.Store, files Files, streams Streams) *Runner {
	ffmpeg, _ := exec.LookPath("ffmpeg")
	ffprobe, _ := exec.LookPath("ffprobe")
	return &Runner{cfg: cfg, store: store, files: files, streams: streams, ffmpeg: ffmpeg, ffprobe: ffprobe,
		log: slog.Default().With("component", "sceniter-optimize"), now: time.Now, playingFor: 2 * time.Minute,
		wake: make(chan struct{}, 1), sched: DefaultSchedule(), base: context.Background()}
}

// Config vrátí technické nastavení fronty.
func (r *Runner) Config() QueueConfig { return r.cfg }

// Schedule vrátí platný rozvrh.
func (r *Runner) Schedule() Schedule {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sched
}

// SetSchedule změní rozvrh za běhu (zapnutí, okno) a frontu probudí.
func (r *Runner) SetSchedule(s Schedule) {
	r.mu.Lock()
	r.sched = s
	r.mu.Unlock()
	r.Kick()
}

// Kick probudí frontu (nová úloha, změna stavu).
func (r *Runner) Kick() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// Recover dokončí stav po pádu nebo restartu serveru. Volá se před startem
// skeneru: přerušená výměna se vrátí podle deníku (originál na místo),
// rozběhnutý převod se zařadí znovu od začátku.
func (r *Runner) Recover(ctx context.Context) {
	jobs, err := r.store.ListOptimizeJobs(ctx, []string{storage.JobRunning, storage.JobVerifying, storage.JobSwapping,
		storage.JobRestoring, storage.JobPaused}, 0)
	if err != nil {
		r.log.Error("obnova fronty převodů", "err", err)
		return
	}
	for _, j := range jobs {
		switch j.State {
		case storage.JobRunning, storage.JobVerifying:
			r.removeWork(j)
			r.update(ctx, j.ID, []string{j.State}, storage.JobQueued, storage.JobUpdate{Reset: true})
		case storage.JobPaused:
			// Pozastavená úloha se po obnovení převede od začátku.
			r.removeWork(j)
		case storage.JobSwapping:
			if r.files == nil {
				continue
			}
			if err := r.files.RollBack(j.Moves); err != nil {
				r.log.Error("přerušená výměna souboru – k ruční kontrole", "job", j.ID, "err", err)
				r.fail(ctx, j.ID, storage.JobSwapping, fmt.Errorf("přerušená výměna: %w", err))
				continue
			}
			r.log.Warn("přerušená výměna vrácena, soubor zůstává původní", "job", j.ID, "soubor", j.SourcePath)
			none := []storage.FileMove{}
			r.update(ctx, j.ID, []string{storage.JobSwapping}, storage.JobReady, storage.JobUpdate{Moves: &none})
		case storage.JobRestoring:
			if r.files == nil {
				continue
			}
			var restore, swap []storage.FileMove
			for _, m := range j.Moves {
				if m.Kind == scanner.MoveRestore {
					restore = append(restore, m)
				} else {
					swap = append(swap, m)
				}
			}
			if err := r.files.RollBack(restore); err != nil {
				r.log.Error("přerušená obnova originálu – k ruční kontrole", "job", j.ID, "err", err)
				msg := fmt.Sprintf("přerušená obnova originálu: %v", err)
				r.update(ctx, j.ID, []string{storage.JobRestoring}, storage.JobError, storage.JobUpdate{Error: &msg})
				continue
			}
			r.update(ctx, j.ID, []string{storage.JobRestoring}, storage.JobDone, storage.JobUpdate{Moves: &swap})
		}
	}
}

// Start spustí frontu na pozadí.
func (r *Runner) Start(ctx context.Context) {
	r.mu.Lock()
	r.base = ctx
	r.mu.Unlock()
	go func() {
		t := time.NewTicker(20 * time.Second)
		defer t.Stop()
		r.tick(ctx)
		for {
			select {
			case <-ctx.Done():
				r.mu.Lock()
				if r.cur != nil {
					r.cur.cancel()
				}
				r.mu.Unlock()
				return
			case <-t.C:
			case <-r.wake:
			}
			r.tick(ctx)
		}
	}()
}

// Status vrátí stav fronty.
func (r *Runner) Status() Status {
	r.mu.Lock()
	defer r.mu.Unlock()
	st := Status{Enabled: r.sched.Enabled, Days: r.sched.DayStatus(), Hold: r.hold,
		WaitingPlay: append([]string{}, r.waiting...)}
	if r.cur != nil {
		id := r.cur.job
		st.Current, st.Suspended = &id, r.cur.suspended
	}
	if r.bulk != nil {
		st.Bulk = r.bulk.copy()
	}
	return st
}

// DayStatus je okno jednoho dne pro administraci.
type DayStatus struct {
	On    bool   `json:"on"`
	Start string `json:"start"` // "HH:MM"
	End   string `json:"end"`
}

// DayStatus vrátí okna dnů ve tvaru pro administraci.
func (s Schedule) DayStatus() []DayStatus {
	out := make([]DayStatus, len(s.Days))
	for i, d := range s.Days {
		out[i] = DayStatus{On: d.On, Start: FormatClock(d.Start), End: FormatClock(d.End)}
	}
	return out
}

// holdReason řekne, proč teď převádět nelze (HoldNone = lze). Vynucená
// úloha nehledí na vypnutí fronty ani na okno; živý převod a zátěž platí.
func (r *Runner) holdReason(sched Schedule, forced bool) string {
	switch {
	case r.ffmpeg == "" || r.ffprobe == "":
		return HoldNoFFmpeg
	case !forced && !sched.Enabled:
		return HoldDisabled
	case !forced && !sched.Allows(r.now()):
		return HoldWindow
	case r.streams != nil && r.streams.LiveTranscodes() > 0:
		return HoldLive
	case r.cfg.MaxLoad > 0 && loadPerCPU() > r.cfg.MaxLoad:
		return HoldLoad
	}
	return HoldNone
}

func (r *Runner) tick(ctx context.Context) {
	if r.files == nil {
		return
	}
	sched := r.Schedule()
	hold := r.holdReason(sched, false)
	forcedHold := r.holdReason(sched, true)

	r.mu.Lock()
	cur := r.cur
	curForced := cur != nil && cur.forced
	r.mu.Unlock()
	// Čeká vynucená úloha: rozběhnutý převod se nejdřív dokončí (fronta má
	// jedno místo), proto ho pozastavení oknem či vypnutím nedrží.
	if cur != nil && !curForced && hold != HoldNone && forcedHold == HoldNone {
		if _, err := r.store.NextOptimizeJob(ctx, storage.JobQueued, true); err == nil {
			curForced = true
		}
	}
	curHold := hold
	if curForced {
		curHold = forcedHold
	}

	r.mu.Lock()
	r.hold = hold
	if cur != nil {
		r.hold = curHold
	}
	if cur != nil && cur.proc != nil && !cur.stopped {
		switch {
		case curHold != HoldNone && !cur.suspended:
			if err := suspend(cur.proc); err == nil {
				cur.suspended = true
				r.log.Info("převod pozastaven", "job", cur.job, "důvod", curHold)
			}
		case curHold == HoldNone && cur.suspended:
			if err := resume(cur.proc); err == nil {
				cur.suspended = false
				r.log.Info("převod pokračuje", "job", cur.job)
			}
		}
	}
	r.mu.Unlock()

	r.swapReady(ctx, !sched.Enabled)

	if cur != nil || forcedHold != HoldNone {
		return
	}
	job, err := r.store.NextOptimizeJob(ctx, storage.JobQueued, hold != HoldNone)
	if errors.Is(err, storage.ErrNotFound) {
		return
	}
	if err != nil {
		r.log.Error("fronta převodů", "err", err)
		return
	}
	ok, err := r.store.UpdateOptimizeJob(ctx, job.ID, []string{storage.JobQueued}, storage.JobRunning,
		storage.JobUpdate{Reset: true, Started: true})
	if err != nil || !ok {
		return
	}
	jctx, cancel := context.WithCancel(ctx)
	a := &active{job: job.ID, cancel: cancel, forced: job.Forced}
	r.mu.Lock()
	r.cur = a
	r.mu.Unlock()
	go func() {
		defer cancel()
		r.run(jctx, job, a)
		r.mu.Lock()
		if r.cur == a {
			r.cur = nil
		}
		r.mu.Unlock()
		r.Kick()
	}()
}

// playing řekne, jestli se soubor právě přehrává (HLS převod nebo uložená
// pozice v posledních minutách – i přímé přehrání bez serveru).
func (r *Runner) playing(ctx context.Context, mediaID uuid.UUID) bool {
	if r.streams != nil && r.streams.MediaSessions(mediaID) > 0 {
		return true
	}
	played, err := r.store.MediaPlayedSince(ctx, mediaID, r.now().Add(-r.playingFor))
	return err != nil || played
}

// swapReady vymění připravené výsledky za originály, které se nepřehrávají.
// forcedOnly (vypnutá fronta): jen vynucené úlohy.
func (r *Runner) swapReady(ctx context.Context, forcedOnly bool) {
	jobs, err := r.store.ListOptimizeJobs(ctx, []string{storage.JobReady}, 0)
	if err != nil {
		r.log.Error("výměna souborů", "err", err)
		return
	}
	var waiting []string
	for _, j := range jobs {
		if forcedOnly && !j.Forced {
			continue
		}
		if j.MediaID == nil {
			r.fail(ctx, j.ID, storage.JobReady, errors.New("soubor už v knihovně není"))
			continue
		}
		if r.playing(ctx, *j.MediaID) {
			waiting = append(waiting, j.ID.String())
			continue
		}
		if err := r.swap(ctx, j); err != nil {
			r.log.Warn("výměna souboru", "job", j.ID, "soubor", j.SourcePath, "err", err)
		}
	}
	r.mu.Lock()
	r.waiting = waiting
	r.mu.Unlock()
}

func (r *Runner) update(ctx context.Context, id uuid.UUID, from []string, to string, u storage.JobUpdate) {
	if _, err := r.store.UpdateOptimizeJob(ctx, id, from, to, u); err != nil {
		r.log.Error("stav úlohy převodu", "job", id, "err", err)
	}
}

func (r *Runner) fail(ctx context.Context, id uuid.UUID, from string, cause error) {
	msg := cause.Error()
	r.update(context.WithoutCancel(ctx), id, []string{from}, storage.JobError,
		storage.JobUpdate{Error: &msg, Finished: true})
}

func (r *Runner) removeWork(j storage.OptimizeJob) {
	if r.files == nil {
		return
	}
	work := scanner.WorkPath(j.SourcePath, j.ID)
	if err := os.RemoveAll(r.files.Abs(work)); err != nil {
		r.log.Warn("úklid pracovní složky", "dir", work, "err", err)
	}
}

// decode načte plán a profil úlohy.
func decode(j *storage.OptimizeJob) (Plan, Profile, error) {
	var (
		plan Plan
		prof Profile
	)
	if err := json.Unmarshal(j.Plan, &plan); err != nil {
		return plan, prof, fmt.Errorf("plán úlohy: %w", err)
	}
	if err := json.Unmarshal(j.Profile, &prof); err != nil {
		return plan, prof, fmt.Errorf("profil úlohy: %w", err)
	}
	return plan, prof, nil
}

// source ověří, že zdroj je pořád ten, který úloha převádí.
func (r *Runner) source(ctx context.Context, j *storage.OptimizeJob) (*model.MediaFile, error) {
	if j.MediaID == nil {
		return nil, errors.New("soubor už v knihovně není")
	}
	mf, err := r.store.GetMedia(ctx, *j.MediaID)
	if err != nil {
		return nil, fmt.Errorf("soubor v knihovně: %w", err)
	}
	if mf.FilePath != j.SourcePath {
		return nil, fmt.Errorf("%w: soubor je teď %s", scanner.ErrSourceChanged, mf.FilePath)
	}
	info, err := os.Stat(r.files.Abs(j.SourcePath))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", scanner.ErrSourceChanged, err)
	}
	if info.Size() != j.SourceSize || (j.SourceMtime != nil && info.ModTime().Unix() != *j.SourceMtime) {
		return nil, fmt.Errorf("%w od zařazení do fronty", scanner.ErrSourceChanged)
	}
	return mf, nil
}

// run převede soubor a zkontroluje výsledek (stav ready), nebo úlohu
// ukončí chybou. Pracovní složka zůstává pro výměnu.
func (r *Runner) run(ctx context.Context, j *storage.OptimizeJob, a *active) {
	work := scanner.WorkPath(j.SourcePath, j.ID)
	workAbs := r.files.Abs(work)
	failed := func(err error) {
		r.mu.Lock()
		stopped := a.stopped
		r.mu.Unlock()
		_ = os.RemoveAll(workAbs)
		if stopped {
			return // stav nastavil Pause nebo Cancel
		}
		if ctx.Err() != nil && errors.Is(err, context.Canceled) {
			// Vypnutí serveru: úloha se po startu převede znovu.
			r.update(context.WithoutCancel(ctx), j.ID, []string{storage.JobRunning, storage.JobPaused}, storage.JobQueued,
				storage.JobUpdate{Reset: true})
			return
		}
		r.log.Warn("převod selhal", "job", j.ID, "soubor", j.SourcePath, "err", err)
		r.fail(ctx, j.ID, storage.JobRunning, err)
		r.fail(ctx, j.ID, storage.JobVerifying, err)
		r.fail(ctx, j.ID, storage.JobPaused, err)
	}

	plan, prof, err := decode(j)
	if err != nil {
		failed(err)
		return
	}
	mf, err := r.source(ctx, j)
	if err != nil {
		failed(err)
		return
	}
	if err := r.files.Writable(j.SourcePath); err != nil {
		failed(err)
		return
	}
	if err := os.MkdirAll(workAbs, 0o755); err != nil {
		failed(fmt.Errorf("pracovní složka: %w", err))
		return
	}
	src := r.files.Abs(j.SourcePath)
	r.log.Info("převod začíná", "job", j.ID, "soubor", j.SourcePath)

	// Externí titulky jako UTF-8 (cp1250 apod.), ASS vyjmout zvlášť.
	in := Inputs{Source: src, External: map[uuid.UUID]string{}, WorkDir: workAbs, Threads: r.cfg.Threads}
	for _, s := range plan.Subtitles {
		switch {
		case s.External != nil && s.Op == "mov_text":
			x := findExternal(mf, *s.External)
			if x == nil {
				failed(fmt.Errorf("externí titulky %s zmizely", s.External))
				return
			}
			data, err := os.ReadFile(r.files.Abs(x.FilePath))
			if err != nil {
				failed(fmt.Errorf("titulky %s: %w", x.FilePath, err))
				return
			}
			name := filepath.Join(workAbs, ExternalName(x.ID, x.Format))
			if err := os.WriteFile(name, []byte(stream.DecodeText(data)), 0o644); err != nil {
				failed(err)
				return
			}
			in.External[x.ID] = name
		case s.Source != nil && extracts(s.Op):
			if err := r.exec(ctx, a, ExtractCommand(src, *s.Source, s.Op, workAbs), 0, nil); err != nil {
				failed(fmt.Errorf("vyjmutí titulků: %w", err))
				return
			}
		}
	}

	duration := 0.0
	if mf.DurationSec != nil {
		duration = *mf.DurationSec
	}
	lastSave := time.Time{}
	onProgress := func(outSec, speed float64) {
		if duration <= 0 || time.Since(lastSave) < 5*time.Second {
			return
		}
		lastSave = time.Now()
		p := min(outSec/duration, 1)
		u := storage.JobUpdate{Progress: &p}
		if speed > 0 {
			eta := int((duration - outSec) / speed)
			u.Speed, u.ETA = &speed, &eta
		}
		r.update(ctx, j.ID, nil, "", u)
	}
	if err := r.exec(ctx, a, Command(plan, prof, *mf, in), duration, onProgress); err != nil {
		failed(fmt.Errorf("převod: %w", err))
		return
	}

	// ---- kontrola ----
	if ok, _ := r.store.UpdateOptimizeJob(ctx, j.ID, []string{storage.JobRunning}, storage.JobVerifying, storage.JobUpdate{}); !ok {
		failed(context.Canceled)
		return
	}
	out := filepath.Join(workAbs, OutputName)
	info, err := os.Stat(out)
	if err != nil {
		failed(fmt.Errorf("výsledek převodu: %w", err))
		return
	}
	probe := scanner.Probe(ctx, r.ffprobe, out)
	if probe != nil && probe.Error == "" && duration > 0 && !SameDuration(probe.DurationSec, duration) {
		// Hlavička zdroje (typicky AVI s neúplným indexem) může délku
		// uvádět špatně. Rozhoduje skutečná délka změřená čtením souboru.
		if measured, err := r.measure(ctx, a, src); err != nil {
			r.log.Warn("změření délky originálu", "job", j.ID, "err", err)
		} else {
			r.log.Info("délka originálu změřena", "job", j.ID, "soubor", j.SourcePath,
				"hlavička", duration, "změřeno", measured, "výsledek", probe.DurationSec)
			if measured > 0 {
				duration = measured
			}
		}
	}
	if err := Verify(probe, plan, duration, j.SourceSize, info.Size()); err != nil {
		failed(err)
		return
	}
	if err := DecodeCheck(ctx, r.ffmpeg, out, probe.DurationSec, 30); err != nil {
		failed(err)
		return
	}
	for _, x := range Extracted(plan, workAbs) {
		if _, err := os.Stat(x.File); err != nil {
			failed(fmt.Errorf("vyjmuté titulky: %w", err))
			return
		}
	}
	one, size := 1.0, info.Size()
	r.update(ctx, j.ID, []string{storage.JobVerifying}, storage.JobReady,
		storage.JobUpdate{Progress: &one, ResultSize: &size, WorkDir: &work})
	r.log.Info("převod hotový, čeká na výměnu", "job", j.ID, "soubor", j.SourcePath,
		"velikost", size, "originál", j.SourceSize)
}

func findExternal(mf *model.MediaFile, id uuid.UUID) *model.ExternalSubtitle {
	for i := range mf.Subtitles {
		if mf.Subtitles[i].ID == id {
			return &mf.Subtitles[i]
		}
	}
	return nil
}

// exec spustí ffmpeg s nízkou prioritou; progress dostává postup (s výstupu
// a rychlost), když je duration > 0.
func (r *Runner) exec(ctx context.Context, a *active, args []string, duration float64, progress func(float64, float64)) error {
	cmd := exec.CommandContext(ctx, r.ffmpeg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &limitWriter{buf: &stderr, max: 16 << 10}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := lowerPriority(cmd.Process, r.cfg.Nice); err != nil {
		r.log.Warn("nice převodu", "err", err)
	}
	r.mu.Lock()
	a.proc = cmd.Process
	r.mu.Unlock()

	sc := bufio.NewScanner(stdout)
	var outSec, speed float64
	for sc.Scan() {
		key, val, _ := strings.Cut(sc.Text(), "=")
		switch key {
		case "out_time_us", "out_time_ms": // obojí je v mikrosekundách
			if us, err := strconv.ParseFloat(val, 64); err == nil {
				outSec = us / 1e6
			}
		case "speed":
			speed, _ = strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(val), "x"), 64)
		case "progress":
			if progress != nil {
				progress(outSec, speed)
			}
		}
	}
	_, _ = io.Copy(io.Discard, stdout)
	err = cmd.Wait()
	r.mu.Lock()
	a.proc = nil
	r.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("%v: %s", err, tail(stderr.String(), 800))
	}
	return nil
}

// measure změří skutečnou délku zdroje: přečte ho celý bez převodu a vezme
// poslední čas z -progress.
func (r *Runner) measure(ctx context.Context, a *active, src string) (float64, error) {
	var last float64
	err := r.exec(ctx, a, MeasureCommand(src), 0, func(outSec, _ float64) { last = outSec })
	return last, err
}

type limitWriter struct {
	buf *bytes.Buffer
	max int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if room := l.max - l.buf.Len(); room > 0 {
		l.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// swap vymění připravený výsledek za originál (stav ready → done).
func (r *Runner) swap(ctx context.Context, j storage.OptimizeJob) error {
	plan, _, err := decode(&j)
	if err != nil {
		r.fail(ctx, j.ID, storage.JobReady, err)
		return err
	}
	mf, err := r.source(ctx, &j)
	if err != nil {
		r.fail(ctx, j.ID, storage.JobReady, err)
		return err
	}
	workAbs := r.files.Abs(scanner.WorkPath(j.SourcePath, j.ID))
	out := filepath.Join(workAbs, OutputName)
	probe := scanner.Probe(ctx, r.ffprobe, out)
	if probe == nil || probe.Error != "" {
		err := errors.New("výsledek převodu nejde prozkoumat")
		r.fail(ctx, j.ID, storage.JobReady, err)
		return err
	}
	var embed []string
	for _, s := range plan.Subtitles {
		if s.External != nil && s.Op == "mov_text" {
			if x := findExternal(mf, *s.External); x != nil {
				embed = append(embed, x.FilePath)
			}
		}
	}
	journaled := false
	err = r.files.ReplaceFile(ctx, scanner.ReplaceRequest{
		MediaID: *j.MediaID, SourcePath: j.SourcePath, SourceSize: j.SourceSize, SourceMtime: j.SourceMtime,
		Output: out, Probe: probe, Extracted: Extracted(plan, workAbs), EmbedSubs: embed,
		Journal: func(moves []storage.FileMove, target, backup string) error {
			ok, err := r.store.UpdateOptimizeJob(ctx, j.ID, []string{storage.JobReady}, storage.JobSwapping,
				storage.JobUpdate{Moves: &moves, TargetPath: &target, BackupPath: &backup})
			if err == nil && !ok {
				err = errors.New("úloha mezitím změnila stav")
			}
			journaled = err == nil
			return err
		},
		Commit: func(in storage.SaveMediaInput, backupSize int64) error {
			return r.store.SwapMedia(ctx, storage.SwapInput{MediaID: *j.MediaID, OldPath: j.SourcePath, Media: in,
				JobID: j.ID, JobFrom: storage.JobSwapping, JobState: storage.JobDone,
				JobUpdate: storage.JobUpdate{BackupSize: &backupSize, Finished: true}})
		},
	})
	if err != nil {
		from := storage.JobReady
		if journaled {
			from = storage.JobSwapping
		}
		r.fail(ctx, j.ID, from, err)
		if !errors.Is(err, scanner.ErrUnclear) {
			_ = os.RemoveAll(workAbs)
		}
		return err
	}
	if r.streams != nil {
		r.streams.StopMedia(*j.MediaID)
	}
	_ = os.RemoveAll(workAbs)
	r.changed()
	return nil
}

// changed oznámí změnu souboru v knihovně.
func (r *Runner) changed() {
	if r.OnChange != nil {
		r.OnChange()
	}
}

// ErrState: úloha není ve stavu, ve kterém jde akce provést.
var ErrState = errors.New("úloha není ve stavu, ve kterém jde akce provést")

var notForced = false

// Force spustí úlohu hned: převede se i mimo okno a při vypnuté frontě
// (živý převod při přehrávání a zátěž ji dál pozastaví). Úloha ve frontě
// jde na řadu jako první, běžící pokračuje, hotová se vymění.
func (r *Runner) Force(ctx context.Context, id uuid.UUID) error {
	forced := true
	ok, err := r.store.UpdateOptimizeJob(ctx, id, []string{storage.JobQueued, storage.JobRunning, storage.JobVerifying,
		storage.JobReady}, "", storage.JobUpdate{Forced: &forced})
	if err != nil {
		return err
	}
	if !ok {
		return ErrState
	}
	r.mu.Lock()
	if r.cur != nil && r.cur.job == id {
		r.cur.forced = true
	}
	r.mu.Unlock()
	r.Kick()
	return nil
}

// Pause pozastaví úlohu. Běžící převod se ukončí (fronta pokračuje dalším
// souborem) a po obnovení začne znovu; hotový výsledek čekající na výměnu
// zůstává.
func (r *Runner) Pause(ctx context.Context, id uuid.UUID) error {
	ok, err := r.store.UpdateOptimizeJob(ctx, id, []string{storage.JobQueued, storage.JobRunning, storage.JobReady},
		storage.JobPaused, storage.JobUpdate{Forced: &notForced})
	if err != nil {
		return err
	}
	if !ok {
		return ErrState
	}
	r.stop(id)
	r.Kick()
	return nil
}

// stop ukončí běžící převod úlohy id (stav už nastavil volající).
func (r *Runner) stop(id uuid.UUID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.cur == nil || r.cur.job != id {
		return false
	}
	r.cur.stopped = true
	if r.cur.proc != nil && r.cur.suspended {
		_ = resume(r.cur.proc) // zastavený proces by na ukončení nereagoval
	}
	r.cur.cancel()
	return true
}

// Resume vrátí pozastavenou úlohu do fronty, nebo k výměně, když už byla
// převedená a zkontrolovaná.
func (r *Runner) Resume(ctx context.Context, id uuid.UUID) error {
	j, err := r.store.GetOptimizeJob(ctx, id)
	if err != nil {
		return err
	}
	to, u := storage.JobQueued, storage.JobUpdate{Reset: true}
	if j.ResultSize != nil && j.WorkDir != nil && r.files != nil {
		if _, err := os.Stat(filepath.Join(r.files.Abs(*j.WorkDir), OutputName)); err == nil {
			to, u = storage.JobReady, storage.JobUpdate{}
		}
	}
	ok, err := r.store.UpdateOptimizeJob(ctx, id, []string{storage.JobPaused}, to, u)
	if err != nil {
		return err
	}
	if !ok {
		return ErrState
	}
	r.Kick()
	return nil
}

// Cancel zruší úlohu; běžící převod ukončí a výsledek zahodí.
func (r *Runner) Cancel(ctx context.Context, id uuid.UUID) error {
	j, err := r.store.GetOptimizeJob(ctx, id)
	if err != nil {
		return err
	}
	ok, err := r.store.UpdateOptimizeJob(ctx, id, []string{storage.JobQueued, storage.JobRunning, storage.JobVerifying,
		storage.JobReady, storage.JobPaused, storage.JobError}, storage.JobCancelled,
		storage.JobUpdate{Finished: true, Forced: &notForced})
	if err != nil {
		return err
	}
	if !ok {
		return ErrState
	}
	if !r.stop(id) {
		r.removeWork(*j)
	}
	r.Kick()
	return nil
}

// Retry zařadí neúspěšnou nebo zrušenou úlohu znovu (zdroj se ověří znovu).
func (r *Runner) Retry(ctx context.Context, id uuid.UUID) error {
	ok, err := r.store.UpdateOptimizeJob(ctx, id, []string{storage.JobError, storage.JobCancelled}, storage.JobQueued,
		storage.JobUpdate{Reset: true, Forced: &notForced})
	if errors.Is(err, storage.ErrConflict) {
		return fmt.Errorf("%w: soubor už má jinou rozpracovanou úlohu", ErrState)
	}
	if err != nil {
		return err
	}
	if !ok {
		return ErrState
	}
	r.Kick()
	return nil
}

// Restore vrátí originál hotové úlohy na místo (stav done → restored).
func (r *Runner) Restore(ctx context.Context, id uuid.UUID) error {
	if r.files == nil {
		return ErrState
	}
	j, err := r.store.GetOptimizeJob(ctx, id)
	if err != nil {
		return err
	}
	if j.State != storage.JobDone || j.BackupPath == nil || j.TargetPath == nil {
		return ErrState
	}
	swapMoves := j.Moves
	err = r.files.RestoreFile(ctx, scanner.RestoreRequest{
		MediaID: j.MediaID, Current: *j.TargetPath, Moves: swapMoves,
		Journal: func(moves []storage.FileMove) error {
			all := append(append([]storage.FileMove{}, swapMoves...), moves...)
			ok, err := r.store.UpdateOptimizeJob(ctx, id, []string{storage.JobDone}, storage.JobRestoring,
				storage.JobUpdate{Moves: &all})
			if err == nil && !ok {
				err = ErrState
			}
			return err
		},
		Commit: func(in *storage.SaveMediaInput) error {
			empty := ""
			var zero int64
			u := storage.JobUpdate{BackupPath: &empty, BackupSize: &zero, Finished: true}
			if in == nil || j.MediaID == nil {
				ok, err := r.store.UpdateOptimizeJob(ctx, id, []string{storage.JobRestoring}, storage.JobRestored, u)
				if err == nil && !ok {
					err = ErrState
				}
				return err
			}
			return r.store.SwapMedia(ctx, storage.SwapInput{MediaID: *j.MediaID, OldPath: *j.TargetPath, Media: *in,
				JobID: id, JobFrom: storage.JobRestoring, JobState: storage.JobRestored, JobUpdate: u})
		},
	})
	if err != nil {
		// Přesuny se vrátily (nebo jsou k ruční kontrole) – úloha zůstává hotová.
		msg := err.Error()
		if errors.Is(err, scanner.ErrUnclear) {
			r.update(ctx, id, []string{storage.JobRestoring}, storage.JobError, storage.JobUpdate{Error: &msg})
		} else {
			r.update(ctx, id, []string{storage.JobRestoring}, storage.JobDone, storage.JobUpdate{Moves: &swapMoves})
		}
		return err
	}
	if r.streams != nil && j.MediaID != nil {
		r.streams.StopMedia(*j.MediaID)
	}
	r.changed()
	return nil
}

// DeleteOriginal smaže originál hotové úlohy z .originals (obnova pak už nejde).
func (r *Runner) DeleteOriginal(ctx context.Context, id uuid.UUID) error {
	if r.files == nil {
		return ErrState
	}
	j, err := r.store.GetOptimizeJob(ctx, id)
	if err != nil {
		return err
	}
	if j.State != storage.JobDone || j.BackupPath == nil {
		return ErrState
	}
	var rels []string
	for _, m := range j.Moves {
		if m.Kind == "original" || m.Kind == "subtitle" {
			rels = append(rels, m.To)
		}
	}
	if err := r.files.RemoveOriginals(rels); err != nil {
		return err
	}
	empty := ""
	var zero int64
	_, err = r.store.UpdateOptimizeJob(ctx, id, []string{storage.JobDone}, "",
		storage.JobUpdate{BackupPath: &empty, BackupSize: &zero})
	return err
}

// loadPerCPU vrátí průměrnou zátěž za minutu na jádro (0, když ji systém nedá).
func loadPerCPU() float64 {
	data, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0
	}
	f := strings.Fields(string(data))
	if len(f) == 0 {
		return 0
	}
	l, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return 0
	}
	return l / float64(runtime.NumCPU())
}
