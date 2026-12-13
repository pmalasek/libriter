package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	corestorage "mediater/internal/core/storage"
	"mediater/internal/sceniter/optimize"
	"mediater/internal/sceniter/storage"
)

// ErrQueueUnavailable: fronta převodů neběží (videoknihovna není nastavená).
var ErrQueueUnavailable = errors.New("fronta převodů není k dispozici")

// ErrJobState: akci nejde v tomto stavu úlohy provést.
var ErrJobState = optimize.ErrState

// WithQueue připojí frontu převodů a práci se soubory knihovny.
func (o *Optimization) WithQueue(q *optimize.Runner, files optimize.Files) *Optimization {
	o.queue, o.files = q, files
	return o
}

// WithSettings připojí úložiště nastavení (rozvrh fronty z administrace).
func (o *Optimization) WithSettings(st SettingsStore) *Optimization {
	o.settings = st
	return o
}

// SettingOptimizeQueue je klíč rozvrhu fronty ve společné tabulce settings.
const SettingOptimizeQueue = "sceniter.optimize_queue"

// SettingsStore čte a zapisuje nastavení (corestorage.Store).
type SettingsStore interface {
	GetSetting(ctx context.Context, key string) (json.RawMessage, error)
	SetSetting(ctx context.Context, key string, value json.RawMessage) error
}

// QueueSettings je rozvrh fronty, jak ho nastavuje administrace.
type QueueSettings struct {
	Enabled bool `json:"enabled"`
	// WindowStart a WindowEnd jsou "HH:MM" (místní čas); stejné = kdykoli.
	WindowStart string `json:"window_start"`
	WindowEnd   string `json:"window_end"`
}

// Schedule ověří nastavení a převede ho na rozvrh fronty.
func (s QueueSettings) Schedule() (optimize.Schedule, error) {
	if strings.TrimSpace(s.WindowStart) == "" || strings.TrimSpace(s.WindowEnd) == "" {
		return optimize.Schedule{}, fmt.Errorf("%w: zadejte začátek i konec okna", ErrInvalid)
	}
	start, end, err := optimize.ParseWindow(s.WindowStart + "-" + s.WindowEnd)
	if err != nil {
		return optimize.Schedule{}, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	return optimize.Schedule{Enabled: s.Enabled, WindowStart: start % (24 * 60), WindowEnd: end % (24 * 60)}, nil
}

// LoadQueueSchedule načte uložený rozvrh; bez záznamu výchozí (vypnuto,
// 00:00–06:00).
func LoadQueueSchedule(ctx context.Context, st SettingsStore) (optimize.Schedule, error) {
	raw, err := st.GetSetting(ctx, SettingOptimizeQueue)
	if errors.Is(err, corestorage.ErrNotFound) {
		return optimize.DefaultSchedule(), nil
	}
	if err != nil {
		return optimize.DefaultSchedule(), err
	}
	var in QueueSettings
	if err := json.Unmarshal(raw, &in); err != nil {
		return optimize.DefaultSchedule(), fmt.Errorf("nastavení fronty převodů: %w", err)
	}
	return in.Schedule()
}

// SaveQueueSettings ověří a uloží rozvrh fronty a hned ho použije.
func (o *Optimization) SaveQueueSettings(ctx context.Context, in QueueSettings) (QueueSettings, error) {
	if o.queue == nil || o.settings == nil {
		return QueueSettings{}, ErrQueueUnavailable
	}
	sched, err := in.Schedule()
	if err != nil {
		return QueueSettings{}, err
	}
	out := QueueSettings{Enabled: sched.Enabled, WindowStart: optimize.FormatClock(sched.WindowStart),
		WindowEnd: optimize.FormatClock(sched.WindowEnd)}
	raw, err := json.Marshal(out)
	if err != nil {
		return QueueSettings{}, err
	}
	if err := o.settings.SetSetting(ctx, SettingOptimizeQueue, raw); err != nil {
		return QueueSettings{}, err
	}
	o.queue.SetSchedule(sched)
	return out, nil
}

// EnqueueRequest vybírá soubory do fronty: konkrétní ID, nebo All = všechny
// výsledky filtru (napříč stránkami).
type EnqueueRequest struct {
	MediaIDs []uuid.UUID `json:"media_ids"`
	All      bool        `json:"all"`
}

// Důvody, proč soubor do fronty nešel.
const (
	SkipNotNeeded = "not_needed" // nic k převodu
	SkipReview    = "review"     // k ruční kontrole
	SkipQueued    = "queued"     // už má rozpracovanou úlohu
	SkipReadOnly  = "read_only"  // do složky nejde zapisovat
)

// EnqueueResult je výsledek zařazení.
type EnqueueResult struct {
	Queued  int            `json:"queued"`
	Skipped map[string]int `json:"skipped"`
}

// Enqueue zařadí soubory do fronty s plánem a profilem platným teď.
func (o *Optimization) Enqueue(ctx context.Context, q OptimizeQuery, req EnqueueRequest, by uuid.UUID) (*EnqueueResult, error) {
	if o.queue == nil || o.files == nil {
		return nil, ErrQueueUnavailable
	}
	if !req.All {
		if len(req.MediaIDs) == 0 || len(req.MediaIDs) > 5000 {
			return nil, fmt.Errorf("%w: vyberte 1–5000 souborů", ErrInvalid)
		}
		q = OptimizeQuery{Goal: q.Goal, MediaIDs: req.MediaIDs, Action: "all"}
	}
	items, err := o.Analyze(ctx, q)
	if err != nil {
		return nil, err
	}
	items = q.Filter(items)
	res := &EnqueueResult{Skipped: map[string]int{}}
	writable := map[string]error{}
	for _, it := range items {
		switch it.Plan.Action {
		case optimize.ActionConvert, optimize.ActionOptional:
		case optimize.ActionReview:
			res.Skipped[SkipReview]++
			continue
		default:
			res.Skipped[SkipNotNeeded]++
			continue
		}
		dir := it.FilePath[:max(strings.LastIndex(it.FilePath, "/"), 0)]
		werr, ok := writable[dir]
		if !ok {
			werr = o.files.Writable(it.FilePath)
			writable[dir] = werr
		}
		if werr != nil {
			res.Skipped[SkipReadOnly]++
			continue
		}
		plan, _ := json.Marshal(it.Plan)
		prof, _ := json.Marshal(it.Profile)
		size, mtime := parseVersion(it.Version)
		id := it.MediaID
		job := &storage.OptimizeJob{MediaID: &id, Kind: it.Kind, Title: jobTitle(it), SourcePath: it.FilePath,
			SourceSize: size, SourceMtime: mtime, Profile: prof, Plan: plan, CreatedBy: &by}
		switch err := o.store.InsertOptimizeJob(ctx, job); {
		case errors.Is(err, storage.ErrConflict):
			res.Skipped[SkipQueued]++
		case err != nil:
			return res, err
		default:
			res.Queued++
		}
	}
	if res.Queued > 0 {
		o.queue.Kick()
	}
	return res, nil
}

// parseVersion rozloží MediaVersion ("velikost@unix").
func parseVersion(v string) (int64, *int64) {
	a, b, _ := strings.Cut(v, "@")
	size, _ := strconv.ParseInt(a, 10, 64)
	if b == "" {
		return size, nil
	}
	t, err := strconv.ParseInt(b, 10, 64)
	if err != nil {
		return size, nil
	}
	return size, &t
}

func jobTitle(it OptimizeItem) string {
	if it.Kind == "episode" && it.Season != nil && it.Episode != nil {
		return fmt.Sprintf("%s · S%02dE%02d", it.Title, *it.Season, *it.Episode)
	}
	if it.Year != nil {
		return fmt.Sprintf("%s (%d)", it.Title, *it.Year)
	}
	return it.Title
}

// JobsResponse je fronta převodů pro administraci.
type JobsResponse struct {
	Jobs   []storage.OptimizeJob `json:"jobs"`
	Status optimize.Status       `json:"status"`
	Counts map[string]int        `json:"counts"`
}

// Jobs vrátí úlohy fronty (rozpracované a posledních pár set hotových).
func (o *Optimization) Jobs(ctx context.Context, states []string) (*JobsResponse, error) {
	if o.queue == nil {
		return nil, ErrQueueUnavailable
	}
	jobs, err := o.store.ListOptimizeJobs(ctx, states, 500)
	if err != nil {
		return nil, err
	}
	all, err := o.store.ListOptimizeJobs(ctx, nil, 100000)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, j := range all {
		counts[j.State]++
	}
	return &JobsResponse{Jobs: jobs, Status: o.queue.Status(), Counts: counts}, nil
}

// JobAction provede akci správce nad úlohou.
func (o *Optimization) JobAction(ctx context.Context, id uuid.UUID, action string) error {
	if o.queue == nil {
		return ErrQueueUnavailable
	}
	switch action {
	case "pause":
		return o.queue.Pause(ctx, id)
	case "resume":
		return o.queue.Resume(ctx, id)
	case "cancel":
		return o.queue.Cancel(ctx, id)
	case "retry":
		return o.queue.Retry(ctx, id)
	case "force":
		return o.queue.Force(ctx, id)
	case "restore":
		return o.queue.Restore(ctx, id)
	case "delete_original":
		return o.queue.DeleteOriginal(ctx, id)
	}
	return fmt.Errorf("%w: neznámá akce %q", ErrInvalid, action)
}

// OriginalItem je originál nahrazený převodem (v .originals).
type OriginalItem struct {
	JobID      uuid.UUID  `json:"job_id"`
	MediaID    *uuid.UUID `json:"media_id,omitempty"`
	Title      string     `json:"title"`
	Path       string     `json:"path"`        // originál v .originals
	SourcePath string     `json:"source_path"` // původní místo
	TargetPath string     `json:"target_path"` // převedený soubor
	Size       int64      `json:"size"`        // originál + přesunuté titulky
	ResultSize int64      `json:"result_size"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
}

// DiskSpace je místo na disku knihovny.
type DiskSpace struct {
	LibraryID uuid.UUID `json:"library_id"`
	Name      string    `json:"name"`
	Free      int64     `json:"free"`
	Total     int64     `json:"total"`
}

// OriginalsResponse jsou originály a volné místo na discích knihoven.
type OriginalsResponse struct {
	Items     []OriginalItem `json:"items"`
	TotalSize int64          `json:"total_size"`
	Disks     []DiskSpace    `json:"disks"`
}

// Originals vrátí originály, které jde obnovit nebo smazat.
func (o *Optimization) Originals(ctx context.Context) (*OriginalsResponse, error) {
	if o.queue == nil || o.files == nil {
		return nil, ErrQueueUnavailable
	}
	jobs, err := o.store.ListOptimizeJobs(ctx, []string{storage.JobDone}, 100000)
	if err != nil {
		return nil, err
	}
	out := &OriginalsResponse{Items: []OriginalItem{}, Disks: []DiskSpace{}}
	for _, j := range jobs {
		if j.BackupPath == nil {
			continue
		}
		it := OriginalItem{JobID: j.ID, MediaID: j.MediaID, Title: j.Title, Path: *j.BackupPath,
			SourcePath: j.SourcePath, TargetPath: deref(j.TargetPath), FinishedAt: j.FinishedAt}
		if j.BackupSize != nil {
			it.Size = *j.BackupSize
		}
		if j.ResultSize != nil {
			it.ResultSize = *j.ResultSize
		}
		out.TotalSize += it.Size
		out.Items = append(out.Items, it)
	}
	libs, err := o.store.ListLibraries(ctx, false)
	if err != nil {
		return nil, err
	}
	for _, l := range libs {
		var st syscall.Statfs_t
		if err := syscall.Statfs(o.files.Abs(l.Dir), &st); err != nil {
			continue
		}
		out.Disks = append(out.Disks, DiskSpace{LibraryID: l.ID, Name: l.Name,
			Free: int64(st.Bavail) * int64(st.Bsize), Total: int64(st.Blocks) * int64(st.Bsize)})
	}
	return out, nil
}

// ClearFinished smaže z fronty dokončené úlohy (zrušené, chybné, obnovené
// a hotové bez originálu) a vrátí jejich počet.
func (o *Optimization) ClearFinished(ctx context.Context) (int, error) {
	if o.queue == nil {
		return 0, ErrQueueUnavailable
	}
	return o.store.ClearFinishedOptimizeJobs(ctx)
}

// ActiveJobs vrátí rozpracované úlohy podle souboru (pro seznam doporučení).
func (o *Optimization) ActiveJobs(ctx context.Context) (map[uuid.UUID]storage.OptimizeJob, error) {
	return o.store.ActiveOptimizeJobs(ctx)
}
