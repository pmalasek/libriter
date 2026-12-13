package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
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

// ErrBulkRunning: jiná hromadná akce ještě běží.
var ErrBulkRunning = optimize.ErrBulkRunning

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
	// Days: sedm dní od pondělí; čas "HH:MM" (místní), stejný od i do =
	// celý den, konec před začátkem = přes půlnoc.
	Days []optimize.DayStatus `json:"days"`
	// WindowStart a WindowEnd jsou starší tvar (jedno okno pro všechny
	// dny); čtou se jen z dříve uloženého nastavení.
	WindowStart string `json:"window_start,omitempty"`
	WindowEnd   string `json:"window_end,omitempty"`
}

// Schedule ověří nastavení a převede ho na rozvrh fronty.
func (s QueueSettings) Schedule() (optimize.Schedule, error) {
	days := s.Days
	if len(days) == 0 && s.WindowStart != "" {
		days = make([]optimize.DayStatus, 7)
		for i := range days {
			days[i] = optimize.DayStatus{On: true, Start: s.WindowStart, End: s.WindowEnd}
		}
	}
	if len(days) != 7 {
		return optimize.Schedule{}, fmt.Errorf("%w: rozvrh musí mít sedm dní", ErrInvalid)
	}
	out := optimize.Schedule{Enabled: s.Enabled}
	for i, d := range days {
		start, err := optimize.ParseClock(d.Start)
		if err != nil {
			return optimize.Schedule{}, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		end, err := optimize.ParseClock(d.End)
		if err != nil {
			return optimize.Schedule{}, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		out.Days[i] = optimize.DayWindow{On: d.On, Start: start % (24 * 60), End: end % (24 * 60)}
	}
	return out, nil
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
	out := QueueSettings{Enabled: sched.Enabled, Days: sched.DayStatus()}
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
	// AcceptLoss: soubory k ruční kontrole zařadit s plánem „Převést
	// i tak“ (správce přijal ztrátu obrázkových titulků a zvuku nad 5.1).
	AcceptLoss bool `json:"accept_loss"`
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

// Enqueue zařadí soubory do fronty s plánem, profilem a skóre platnými teď.
// Zápis jde po dávkách v transakcích; zápis do knihovny se ověří jednou
// na knihovnu (jednotlivou složku ověří převod, než začne).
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
	jobs := make([]*storage.OptimizeJob, 0, len(items))
	var speeds *optimize.Speeds
	for _, it := range items {
		switch it.Plan.Action {
		case optimize.ActionConvert, optimize.ActionOptional:
		case optimize.ActionReview:
			if !req.AcceptLoss || it.ForcePlan == nil {
				res.Skipped[SkipReview]++
				continue
			}
			if speeds == nil {
				sp := o.speeds(ctx)
				speeds = &sp
			}
			it.Plan = *it.ForcePlan
			it.Score = scoreOf(it.Plan, it, *speeds)
		default:
			res.Skipped[SkipNotNeeded]++
			continue
		}
		lib, _, _ := strings.Cut(it.FilePath, "/")
		werr, ok := writable[lib]
		if !ok {
			werr = o.files.Writable(lib + "/.optimize-check")
			writable[lib] = werr
		}
		if werr != nil {
			res.Skipped[SkipReadOnly]++
			continue
		}
		plan, _ := json.Marshal(it.Plan)
		prof, _ := json.Marshal(it.Profile)
		size, mtime := parseVersion(it.Version)
		id := it.MediaID
		jobs = append(jobs, &storage.OptimizeJob{MediaID: &id, Kind: it.Kind, Title: jobTitle(it), SourcePath: it.FilePath,
			SourceSize: size, SourceMtime: mtime, Profile: prof, Plan: plan, CreatedBy: &by, Score: it.Score.Value,
			EstSeconds: math.Round(it.Score.Cost)})
	}
	inserted, conflicts, err := o.store.InsertOptimizeJobs(ctx, jobs)
	res.Queued = inserted
	if conflicts > 0 {
		res.Skipped[SkipQueued] += conflicts
	}
	if err != nil {
		return res, err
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

// JobsQuery vybírá úlohy fronty pro výpis.
type JobsQuery struct {
	States  []string
	Search  string
	Page    int
	PerPage int
}

// QueueSummary je odhad, kolik práce fronta ještě má.
type QueueSummary struct {
	// Pending: úlohy, které převod ještě čeká (fronta, běžící, pozastavené).
	Pending int `json:"pending"`
	// RemainingSeconds: odhad doby převodu všech čekajících úloh.
	RemainingSeconds float64 `json:"remaining_seconds"`
	// FinishAt: kdy podle rozvrhu dnů fronta skončí (nil = převádí se
	// kdykoli, nebo rozvrh nemá žádný den).
	FinishAt *time.Time `json:"finish_at,omitempty"`
	// NoDays: rozvrh nemá žádný den k převodu.
	NoDays bool `json:"no_days,omitempty"`
	// SourceSize: velikost čekajících souborů.
	SourceSize int64 `json:"source_size"`
	// Speeds: rychlosti použité v odhadu (změřené, nebo výchozí).
	Speeds optimize.Speeds `json:"speeds"`
}

// JobsResponse je stránka fronty převodů pro administraci.
type JobsResponse struct {
	Jobs    []storage.OptimizeJob `json:"jobs"`
	Total   int                   `json:"total"`
	Page    int                   `json:"page"`
	PerPage int                   `json:"per_page"`
	Status  optimize.Status       `json:"status"`
	Counts  map[string]int        `json:"counts"`
	Summary QueueSummary          `json:"summary"`
	// Clearable: dokončené úlohy, které smaže „Vyčistit dokončené“.
	Clearable int `json:"clearable"`
}

// Jobs vrátí stránku úloh (bez plánů), stav fronty, počty a odhad doby.
func (o *Optimization) Jobs(ctx context.Context, q JobsQuery) (*JobsResponse, error) {
	if o.queue == nil {
		return nil, ErrQueueUnavailable
	}
	perPage, page := pageOf(q.Page, q.PerPage)
	p, err := o.store.PageOptimizeJobs(ctx, storage.JobFilter{States: q.States, Search: q.Search, Page: page, PerPage: perPage})
	if err != nil {
		return nil, err
	}
	counts, err := o.store.CountOptimizeJobs(ctx)
	if err != nil {
		return nil, err
	}
	summary, err := o.summary(ctx)
	if err != nil {
		return nil, err
	}
	clearable, err := o.store.CountFinishedOptimizeJobs(ctx)
	if err != nil {
		return nil, err
	}
	return &JobsResponse{Jobs: p.Jobs, Total: p.Total, Page: page, PerPage: perPage, Status: o.queue.Status(),
		Counts: counts, Summary: summary, Clearable: clearable}, nil
}

// summary odhadne zbývající dobu převodu fronty ze součtu odhadů úloh
// (spočítaných při zařazení a přepočtu priority).
func (o *Optimization) summary(ctx context.Context) (QueueSummary, error) {
	e, err := o.store.OptimizeQueueEstimate(ctx)
	if err != nil {
		return QueueSummary{}, err
	}
	out := QueueSummary{Pending: e.Pending, RemainingSeconds: math.Round(e.Seconds), SourceSize: e.SourceSize,
		Speeds: o.speeds(ctx)}
	switch s := o.queue.Schedule(); {
	case s.Never():
		out.NoDays = true
	case !s.Anytime() && out.RemainingSeconds > 0:
		if at, ok := s.AvailableUntil(time.Now(), out.RemainingSeconds); ok {
			out.FinishAt = &at
		}
	}
	return out, nil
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

// OriginalsQuery vybírá originály pro výpis.
type OriginalsQuery struct {
	Search  string
	Page    int
	PerPage int
}

// OriginalsResponse je stránka originálů, součty za celý filtr a volné
// místo na discích knihoven.
type OriginalsResponse struct {
	Items      []OriginalItem `json:"items"`
	Total      int            `json:"total"`
	Page       int            `json:"page"`
	PerPage    int            `json:"per_page"`
	TotalSize  int64          `json:"total_size"`
	ResultSize int64          `json:"result_size"`
	Disks      []DiskSpace    `json:"disks"`
	// Bulk je poslední hromadná akce (průběh obnovy či mazání).
	Bulk *optimize.BulkStatus `json:"bulk,omitempty"`
}

// originalsFilter vybírá hotové úlohy s uloženým originálem.
func originalsFilter(search string) storage.JobFilter {
	return storage.JobFilter{States: []string{storage.JobDone}, WithBackup: true, Search: search}
}

// Originals vrátí stránku originálů, které jde obnovit nebo smazat.
func (o *Optimization) Originals(ctx context.Context, q OriginalsQuery) (*OriginalsResponse, error) {
	if o.queue == nil || o.files == nil {
		return nil, ErrQueueUnavailable
	}
	perPage, page := pageOf(q.Page, q.PerPage)
	f := originalsFilter(q.Search)
	f.Page, f.PerPage = page, perPage
	p, err := o.store.PageOptimizeJobs(ctx, f)
	if err != nil {
		return nil, err
	}
	out := &OriginalsResponse{Items: []OriginalItem{}, Disks: []DiskSpace{}, Total: p.Total, Page: page, PerPage: perPage,
		TotalSize: p.BackupSize, ResultSize: p.ResultSize, Bulk: o.queue.BulkStatus()}
	for _, j := range p.Jobs {
		it := OriginalItem{JobID: j.ID, MediaID: j.MediaID, Title: j.Title, Path: deref(j.BackupPath),
			SourcePath: j.SourcePath, TargetPath: deref(j.TargetPath), FinishedAt: j.FinishedAt}
		if j.BackupSize != nil {
			it.Size = *j.BackupSize
		}
		if j.ResultSize != nil {
			it.ResultSize = *j.ResultSize
		}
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

// BulkFilter vybírá úlohy hromadné akce místo výčtu ID.
type BulkFilter struct {
	// State: stavy oddělené čárkou (prázdné = všechny).
	State  string `json:"state"`
	Search string `json:"q"`
	// Originals: hotové úlohy s uloženým originálem (pohled Originály).
	Originals bool `json:"originals"`
}

// BulkRequest je hromadná akce nad vybranými úlohami nebo nad filtrem.
type BulkRequest struct {
	Action string      `json:"action"`
	JobIDs []uuid.UUID `json:"job_ids"`
	Filter *BulkFilter `json:"filter"`
}

// BulkResult říká, kolik úloh dávka zpracuje.
type BulkResult struct {
	Total int `json:"total"`
}

var bulkActions = []string{"restore", "delete_original", "cancel", "pause", "resume", "retry", "force"}

// Bulk spustí hromadnou akci na pozadí; průběh je ve stavu fronty
// (status.bulk). ErrBulkRunning, když jiná ještě běží.
func (o *Optimization) Bulk(ctx context.Context, req BulkRequest) (*BulkResult, error) {
	if o.queue == nil {
		return nil, ErrQueueUnavailable
	}
	if !slices.Contains(bulkActions, req.Action) {
		return nil, fmt.Errorf("%w: neznámá akce %q", ErrInvalid, req.Action)
	}
	ids := req.JobIDs
	if req.Filter != nil {
		f := storage.JobFilter{Search: strings.TrimSpace(req.Filter.Search)}
		if req.Filter.Originals {
			f = originalsFilter(f.Search)
		} else if req.Filter.State != "" {
			f.States = strings.Split(req.Filter.State, ",")
		}
		var err error
		if ids, err = o.store.OptimizeJobIDs(ctx, f); err != nil {
			return nil, err
		}
	} else {
		seen := make(map[uuid.UUID]bool, len(ids))
		ids = slices.DeleteFunc(slices.Clone(ids), func(id uuid.UUID) bool {
			dup := seen[id]
			seen[id] = true
			return dup
		})
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: žádné úlohy", ErrInvalid)
	}
	action := req.Action
	err := o.queue.Bulk(action, ids, func(ctx context.Context, id uuid.UUID) error {
		return o.JobAction(ctx, id, action)
	})
	if err != nil {
		return nil, err
	}
	return &BulkResult{Total: len(ids)}, nil
}

// CancelBulk zastaví běžící hromadnou akci po rozpracované položce.
func (o *Optimization) CancelBulk() error {
	if o.queue == nil {
		return ErrQueueUnavailable
	}
	o.queue.CancelBulk()
	return nil
}

// ClearFinished smaže z fronty dokončené úlohy (zrušené, chybné, obnovené
// a hotové bez originálu) a vrátí jejich počet.
func (o *Optimization) ClearFinished(ctx context.Context) (int, error) {
	if o.queue == nil {
		return 0, ErrQueueUnavailable
	}
	return o.store.ClearFinishedOptimizeJobs(ctx)
}
