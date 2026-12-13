package service

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"mediater/internal/sceniter/optimize"
	"mediater/internal/sceniter/storage"
)

// Analýza celé knihovny (tisíce souborů, pro každý rozhodnutí o přehrávání
// pro všechny klienty) je drahá – výsledek se drží v paměti po cílech
// a filtry, řazení a stránkování běží nad ním. Zneplatní ho změna knihovny,
// profilu nebo výměna souboru frontou; statistiky přehrávání a zájem
// o tituly se obnoví nejpozději po analysisTTL.
const (
	analysisTTL = 10 * time.Minute
	// interestWatchingDays: seriál, ze kterého někdo za tu dobu něco viděl,
	// se sleduje (jeho díly jsou zajímavé).
	interestWatchingDays = 60
	// interestRecentDays: soubor přidaný za tu dobu je nový.
	interestRecentDays = 30
	// rescoreEvery: jak často se přepočítá skóre úloh ve frontě.
	rescoreEvery = 30 * time.Minute
)

type analysisCache struct {
	mu      sync.Mutex
	build   sync.Mutex // souběžné požadavky sdílí jeden výpočet
	gen     uint64
	entries map[optimize.Goal]*analysisEntry
}

type analysisEntry struct {
	items []OptimizeItem
	gen   uint64
	built time.Time
}

// Invalidate zahodí spočítanou analýzu (změna knihovny, profilu, výměna).
func (o *Optimization) Invalidate() {
	o.cache.mu.Lock()
	o.cache.gen++
	o.cache.mu.Unlock()
}

func (c *analysisCache) get(goal optimize.Goal) ([]OptimizeItem, uint64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entries[goal]
	if e != nil && e.gen == c.gen && time.Since(e.built) < analysisTTL {
		return e.items, c.gen, true
	}
	return nil, c.gen, false
}

// analysis vrátí analýzu celé knihovny pro cíl goal ("" = cíl profilů).
// Vrácený řez je sdílený – volající ho nesmí měnit.
func (o *Optimization) analysis(ctx context.Context, goal optimize.Goal) ([]OptimizeItem, error) {
	if items, _, ok := o.cache.get(goal); ok {
		return items, nil
	}
	o.cache.build.Lock()
	defer o.cache.build.Unlock()
	items, gen, ok := o.cache.get(goal)
	if ok {
		return items, nil
	}
	start := time.Now()
	items, err := o.computeAnalysis(ctx, goal)
	if err != nil {
		return nil, err
	}
	o.cache.mu.Lock()
	if o.cache.entries == nil {
		o.cache.entries = map[optimize.Goal]*analysisEntry{}
	}
	o.cache.entries[goal] = &analysisEntry{items: items, gen: gen, built: time.Now()}
	o.cache.mu.Unlock()
	slog.Debug("sceniter: analýza optimalizace", "souborů", len(items), "cíl", goal, "trvala", time.Since(start))
	return items, nil
}

// speeds vrátí rychlosti trvalého převodu změřené na dokončených úlohách.
func (o *Optimization) speeds(ctx context.Context) optimize.Speeds {
	samples, err := o.store.OptimizeSpeedSamples(ctx, 200)
	if err != nil {
		slog.Warn("sceniter: rychlosti převodů", "err", err)
		return optimize.DefaultSpeeds()
	}
	enc := make([]optimize.SpeedSample, 0, len(samples))
	for _, s := range samples {
		enc = append(enc, optimize.SpeedSample{Encode: s.VideoOp == optimize.OpEncode, Width: s.Width, Height: s.Height,
			Speed: s.Speed})
	}
	return optimize.MeasuredSpeeds(enc)
}

// computeAnalysis projde celou knihovnu: plán převodu, přehrávání za
// OptimizeUsageDays, zájem o tituly a skóre.
func (o *Optimization) computeAnalysis(ctx context.Context, goal optimize.Goal) ([]OptimizeItem, error) {
	media, err := o.store.ListOptimizeMedia(ctx, storage.OptimizeFilter{})
	if err != nil {
		return nil, err
	}
	profiles, err := o.Profiles(ctx)
	if err != nil {
		return nil, err
	}
	usage, err := o.store.PlaybackFileStats(ctx, storage.PlaybackFilter{Days: OptimizeUsageDays}, 0)
	if err != nil {
		return nil, err
	}
	byMedia := make(map[uuid.UUID]storage.PlaybackFileUsage, len(usage))
	for _, u := range usage {
		byMedia[u.MediaID] = u
	}
	now := time.Now()
	interests, err := o.store.OptimizeInterests(ctx, now.AddDate(0, 0, -interestWatchingDays), now.AddDate(0, 0, -interestRecentDays))
	if err != nil {
		return nil, err
	}
	speeds := o.speeds(ctx)
	out := make([]OptimizeItem, 0, len(media))
	for _, m := range media {
		p := profiles.For(m.Kind, m.LibraryID, m.ShowID)
		if goal != "" {
			p.Goal = goal
		}
		item := OptimizeItem{MediaID: m.ID, Kind: m.Kind, MovieID: m.MovieID, ShowID: m.ShowID, EpisodeID: m.EpisodeID,
			Title: m.Title, Year: m.Year, Season: m.Season, Episode: m.Episode, LibraryID: m.LibraryID,
			LibraryName: m.LibraryName, FilePath: m.FilePath, SizeBytes: m.SizeBytes, DurationSec: m.DurationSec,
			Container: m.Container, VideoCodec: m.VideoCodec, Width: m.Width, Height: m.Height,
			Audio: []TrackBrief{}, Subtitles: []TrackBrief{}, Profile: p, Version: MediaVersion(m.MediaFile),
			Plan: optimize.Analyze(m.MediaFile, p, m.LibraryLanguage)}
		for _, s := range m.Streams {
			b := TrackBrief{Index: s.Index, Codec: deref(s.Codec), Language: s.Language, Comment: s.IsComment}
			if s.Channels != nil {
				b.Channels = *s.Channels
			}
			switch s.Kind {
			case "audio":
				item.Audio = append(item.Audio, b)
				item.Surround = item.Surround || b.Channels >= 6
			case "subtitle":
				item.Subtitles = append(item.Subtitles, b)
			}
		}
		for _, x := range m.Subtitles {
			item.Subtitles = append(item.Subtitles, TrackBrief{Codec: x.Format, Language: x.Language, External: true})
		}
		if u, ok := byMedia[m.ID]; ok {
			item.Usage = OptimizeUsage{Plays: u.Plays, Seconds: u.Seconds, TranscodeSeconds: u.TranscodeSeconds,
				AudioSeconds: u.AudioSeconds, RemuxSeconds: u.RemuxSeconds}
		}
		in := interests[m.ID]
		item.interest = optimize.Interest{InProgress: in.InProgress, Watchlist: in.Watchlist, Recent: in.Recent}
		item.Score = scoreOf(item.Plan, item, speeds)
		if item.Plan.Action == optimize.ActionReview && !slices.Contains(item.Plan.Reasons, optimize.ReasonNoProbe) {
			fp := optimize.AnalyzeWith(m.MediaFile, p, m.LibraryLanguage, optimize.Options{AcceptLoss: true})
			if fp.Action == optimize.ActionConvert || fp.Action == optimize.ActionOptional {
				item.ForcePlan = &fp
			}
		}
		out = append(out, item)
	}
	sortItems(out)
	return out, nil
}

// scoreOf spočítá skóre plánu pro soubor (plán může být uložený u úlohy).
func scoreOf(plan optimize.Plan, it OptimizeItem, speeds optimize.Speeds) optimize.Score {
	dur := 0.0
	if it.DurationSec != nil {
		dur = *it.DurationSec
	}
	return optimize.ComputeScore(optimize.ScoreInput{Plan: plan, Interest: it.interest, DurationSec: dur,
		SizeBytes: it.SizeBytes, Speeds: speeds,
		Usage: optimize.Usage{TranscodeSeconds: it.Usage.TranscodeSeconds, AudioSeconds: it.Usage.AudioSeconds,
			RemuxSeconds: it.Usage.RemuxSeconds}})
}

// Analyze vrátí doporučení pro soubory podle knihovny, seriálu a ID (bez
// ostatních filtrů a stránkování), seřazená podle priority. Vrácené
// položky jsou kopie – volající je smí měnit.
func (o *Optimization) Analyze(ctx context.Context, q OptimizeQuery) ([]OptimizeItem, error) {
	all, err := o.analysis(ctx, q.Goal)
	if err != nil {
		return nil, err
	}
	var ids map[uuid.UUID]bool
	if q.MediaIDs != nil {
		ids = make(map[uuid.UUID]bool, len(q.MediaIDs))
		for _, id := range q.MediaIDs {
			ids[id] = true
		}
	}
	out := make([]OptimizeItem, 0, len(all))
	for _, it := range all {
		if q.LibraryID != nil && it.LibraryID != *q.LibraryID ||
			q.ShowID != nil && (it.ShowID == nil || *it.ShowID != *q.ShowID) ||
			ids != nil && !ids[it.MediaID] {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

var actionGroup = map[optimize.Action]int{optimize.ActionConvert: 0, optimize.ActionOptional: 0, optimize.ActionReview: 1,
	optimize.ActionNone: 2}

// sortItems: k převodu podle skóre (přínos / cena), pak k ruční kontrole,
// nakonec vyhovující; při shodě větší soubor dřív.
func sortItems(items []OptimizeItem) {
	slices.SortStableFunc(items, func(a, b OptimizeItem) int {
		return cmp.Or(
			cmp.Compare(actionGroup[a.Plan.Action], actionGroup[b.Plan.Action]),
			cmp.Compare(b.Score.Value, a.Score.Value),
			cmp.Compare(b.SizeBytes, a.SizeBytes),
			strings.Compare(a.FilePath, b.FilePath),
		)
	})
}

// Rescore přepočítá skóre úloh ve frontě podle dnešních statistik, zájmu
// a změřené rychlosti (plán úlohy zůstává ten uložený při zařazení).
func (o *Optimization) Rescore(ctx context.Context) error {
	items, err := o.analysis(ctx, "")
	if err != nil {
		return err
	}
	byMedia := make(map[uuid.UUID]*OptimizeItem, len(items))
	for i := range items {
		byMedia[items[i].MediaID] = &items[i]
	}
	pending, err := o.store.PendingOptimizeJobs(ctx)
	if err != nil {
		return err
	}
	speeds := o.speeds(ctx)
	est := map[uuid.UUID]storage.JobEstimate{}
	for _, j := range pending {
		if j.State != storage.JobQueued || j.MediaID == nil {
			continue
		}
		it := byMedia[*j.MediaID]
		if it == nil {
			continue
		}
		var plan optimize.Plan
		if json.Unmarshal(j.Plan, &plan) != nil {
			continue
		}
		sc := scoreOf(plan, *it, speeds)
		est[j.ID] = storage.JobEstimate{Score: sc.Value, EstSeconds: math.Round(sc.Cost)}
	}
	return o.store.SetOptimizeScores(ctx, est)
}

// StartRescore přepočítává skóre fronty na pozadí (po startu a pak
// každých rescoreEvery).
func (o *Optimization) StartRescore(ctx context.Context) {
	go func() {
		t := time.NewTimer(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			if err := o.Rescore(ctx); err != nil && ctx.Err() == nil {
				slog.Warn("sceniter: přepočet priority fronty", "err", err)
			}
			t.Reset(rescoreEvery)
		}
	}()
}

// ---- pohled podle seriálů ----

// OptimizeShow je seriál se součty doporučení jeho dílů.
type OptimizeShow struct {
	ShowID      uuid.UUID `json:"show_id"`
	Title       string    `json:"title"`
	LibraryName string    `json:"library_name"`
	Files       int       `json:"files"`
	// ToConvert: díly k převodu (convert, optional) bez rozpracované úlohy.
	ToConvert        int     `json:"to_convert"`
	Queued           int     `json:"queued"`
	SizeBytes        int64   `json:"size_bytes"`
	Score            float64 `json:"score"`
	TranscodeSeconds int64   `json:"transcode_seconds"`
}

// OptimizeShowList je stránka seriálů.
type OptimizeShowList struct {
	Items   []OptimizeShow `json:"items"`
	Total   int            `json:"total"`
	Page    int            `json:"page"`
	PerPage int            `json:"per_page"`
}

// Shows seskupí doporučení dílů podle seriálu (filtry jako List), seřazené
// podle součtu skóre.
func (o *Optimization) Shows(ctx context.Context, q OptimizeQuery) (*OptimizeShowList, error) {
	all, err := o.Analyze(ctx, q)
	if err != nil {
		return nil, err
	}
	active, err := o.store.ActiveJobMediaIDs(ctx)
	if err != nil {
		return nil, err
	}
	// Díly ve frontě se počítají jen do Queued; seriál, který má ve frontě
	// všechno, mezi doporučeními není.
	index := map[uuid.UUID]int{}
	shows := []OptimizeShow{}
	for _, it := range all {
		if it.ShowID == nil || !q.matches(it) || !q.matchesAction(it) {
			continue
		}
		i, ok := index[*it.ShowID]
		if !ok {
			i = len(shows)
			index[*it.ShowID] = i
			shows = append(shows, OptimizeShow{ShowID: *it.ShowID, Title: it.Title, LibraryName: it.LibraryName})
		}
		s := &shows[i]
		if active[it.MediaID] {
			s.Queued++
			continue
		}
		s.Files++
		s.SizeBytes += it.SizeBytes
		s.Score += it.Score.Value
		s.TranscodeSeconds += it.Usage.TranscodeSeconds
		if it.Plan.Action == optimize.ActionConvert || it.Plan.Action == optimize.ActionOptional {
			s.ToConvert++
		}
	}
	shows = slices.DeleteFunc(shows, func(s OptimizeShow) bool { return s.Files == 0 })
	slices.SortStableFunc(shows, func(a, b OptimizeShow) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(b.SizeBytes, a.SizeBytes), strings.Compare(a.Title, b.Title))
	})
	perPage, page := pageOf(q.Page, q.PerPage)
	from := min((page-1)*perPage, len(shows))
	to := min(from+perPage, len(shows))
	return &OptimizeShowList{Items: shows[from:to], Total: len(shows), Page: page, PerPage: perPage}, nil
}

// pageOf vrátí platnou velikost a číslo stránky (výchozí 50, nejvýš 200).
func pageOf(page, perPage int) (int, int) {
	if perPage <= 0 {
		perPage = 50
	}
	return min(perPage, 200), max(page, 1)
}
