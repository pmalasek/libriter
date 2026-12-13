package service

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/optimize"
	"mediater/internal/sceniter/storage"
	"mediater/internal/sceniter/stream"
)

// OptimizeUsageDays je období statistik přehrávání pro řazení doporučení.
const OptimizeUsageDays = 90

// Optimization je analýza knihovny pro stránku Optimalizace.
type Optimization struct {
	store *storage.Store
	// queue a files jsou nil, když videoknihovna není nastavená (jen analýza).
	queue *optimize.Runner
	files optimize.Files
	// settings je úložiště rozvrhu fronty (nil = jen analýza).
	settings SettingsStore
}

func NewOptimization(store *storage.Store) *Optimization { return &Optimization{store: store} }

// ---- profily ----

// ProfileSet řeší profil souboru: seriál > knihovna > druh > výchozí.
type ProfileSet struct {
	rows []storage.OptimizeProfileRow
}

// Profiles načte přepisy profilů.
func (o *Optimization) Profiles(ctx context.Context) (*ProfileSet, error) {
	rows, err := o.store.ListOptimizeProfiles(ctx)
	if err != nil {
		return nil, err
	}
	return &ProfileSet{rows: rows}, nil
}

// For vrátí profil pro soubor daného druhu v knihovně a seriálu.
func (ps *ProfileSet) For(kind string, libraryID uuid.UUID, showID *uuid.UUID) optimize.Profile {
	p := optimize.DefaultProfile(kind)
	best := -1
	for _, r := range ps.rows {
		if r.Kind != kind {
			continue
		}
		rank := -1
		switch {
		case r.ShowID != nil:
			if showID != nil && *r.ShowID == *showID {
				rank = 2
			}
		case r.LibraryID != nil:
			if *r.LibraryID == libraryID {
				rank = 1
			}
		default:
			rank = 0
		}
		if rank > best {
			var candidate optimize.Profile
			if json.Unmarshal([]byte(r.JSON), &candidate) == nil && candidate.Validate() == nil {
				p, best = candidate, rank
			}
		}
	}
	return p
}

// ProfileOverride je přepis profilu, jak ho vidí administrace.
type ProfileOverride struct {
	Kind      string           `json:"kind"`
	LibraryID *uuid.UUID       `json:"library_id,omitempty"`
	ShowID    *uuid.UUID       `json:"show_id,omitempty"`
	Profile   optimize.Profile `json:"profile"`
}

// ProfilesResponse jsou výchozí profily a uložené přepisy.
type ProfilesResponse struct {
	Defaults  map[string]optimize.Profile `json:"defaults"`
	Overrides []ProfileOverride           `json:"overrides"`
}

// ListProfiles vrátí výchozí profily a přepisy.
func (o *Optimization) ListProfiles(ctx context.Context) (*ProfilesResponse, error) {
	rows, err := o.store.ListOptimizeProfiles(ctx)
	if err != nil {
		return nil, err
	}
	out := &ProfilesResponse{Defaults: map[string]optimize.Profile{
		model.KindMovie:   optimize.DefaultProfile(model.KindMovie),
		model.KindEpisode: optimize.DefaultProfile(model.KindEpisode),
	}, Overrides: []ProfileOverride{}}
	for _, r := range rows {
		var p optimize.Profile
		if json.Unmarshal([]byte(r.JSON), &p) != nil {
			continue
		}
		out.Overrides = append(out.Overrides, ProfileOverride{Kind: r.Kind, LibraryID: r.LibraryID, ShowID: r.ShowID, Profile: p})
	}
	return out, nil
}

// SaveProfile uloží přepis profilu; profile nil přepis smaže.
func (o *Optimization) SaveProfile(ctx context.Context, kind string, libraryID, showID *uuid.UUID, profile *optimize.Profile) error {
	if kind != model.KindMovie && kind != model.KindEpisode {
		return fmt.Errorf("%w: druh musí být movie nebo episode", ErrInvalid)
	}
	if libraryID != nil && showID != nil {
		return fmt.Errorf("%w: zadejte knihovnu, nebo seriál", ErrInvalid)
	}
	if showID != nil && kind != model.KindEpisode {
		return fmt.Errorf("%w: profil seriálu platí pro díly", ErrInvalid)
	}
	row := storage.OptimizeProfileRow{Kind: kind, LibraryID: libraryID, ShowID: showID}
	if profile != nil {
		if err := profile.Validate(); err != nil {
			return fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		data, err := json.Marshal(profile)
		if err != nil {
			return err
		}
		row.JSON = string(data)
	}
	return o.store.SaveOptimizeProfile(ctx, row)
}

// ---- analýza ----

// TrackBrief je stručný popis stopy pro seznam.
type TrackBrief struct {
	Index    int     `json:"index,omitempty"`
	Codec    string  `json:"codec"`
	Channels int     `json:"channels,omitempty"`
	Language *string `json:"language,omitempty"`
	Comment  bool    `json:"comment,omitempty"`
	External bool    `json:"external,omitempty"`
}

// OptimizeUsage je přehrávání souboru přes server za OptimizeUsageDays.
type OptimizeUsage struct {
	Plays            int   `json:"plays"`
	Seconds          int64 `json:"seconds"`
	TranscodeSeconds int64 `json:"transcode_seconds"`
	AudioSeconds     int64 `json:"transcode_audio_seconds"`
	RemuxSeconds     int64 `json:"remux_seconds"`
}

// OptimizeItem je soubor s doporučením.
type OptimizeItem struct {
	MediaID     uuid.UUID        `json:"media_id"`
	Kind        string           `json:"kind"`
	MovieID     *uuid.UUID       `json:"movie_id,omitempty"`
	ShowID      *uuid.UUID       `json:"show_id,omitempty"`
	EpisodeID   *uuid.UUID       `json:"episode_id,omitempty"`
	Title       string           `json:"title"`
	Year        *int             `json:"year,omitempty"`
	Season      *int             `json:"season,omitempty"`
	Episode     *int             `json:"episode,omitempty"`
	LibraryID   uuid.UUID        `json:"library_id"`
	LibraryName string           `json:"library_name"`
	FilePath    string           `json:"file_path"`
	SizeBytes   int64            `json:"size_bytes"`
	DurationSec *float64         `json:"duration_sec,omitempty"`
	Container   *string          `json:"container,omitempty"`
	VideoCodec  *string          `json:"video_codec,omitempty"`
	Width       *int             `json:"width,omitempty"`
	Height      *int             `json:"height,omitempty"`
	Audio       []TrackBrief     `json:"audio"`
	Subtitles   []TrackBrief     `json:"subtitles"`
	Surround    bool             `json:"surround"`
	Plan        optimize.Plan    `json:"plan"`
	Profile     optimize.Profile `json:"profile"`
	Usage       OptimizeUsage    `json:"usage"`
	// Version je verze zdroje (velikost a čas změny) – úloha převodu ji ověří.
	Version string `json:"version"`
	// Job je rozpracovaná úloha převodu souboru.
	Job *JobBrief `json:"job,omitempty"`
}

// JobBrief je stav rozpracované úlohy u souboru v seznamu.
type JobBrief struct {
	ID       uuid.UUID `json:"id"`
	State    string    `json:"state"`
	Progress float64   `json:"progress"`
}

// OptimizeQuery jsou filtry seznamu. Prázdná hodnota = bez omezení.
type OptimizeQuery struct {
	Goal      optimize.Goal // přepíše cíl profilů (náhled jiného cíle)
	LibraryID *uuid.UUID
	ShowID    *uuid.UUID
	MediaIDs  []uuid.UUID
	Kind      string // movie | episode
	Action    string // todo (výchozí: convert+optional+review) | convert | optional | review | none | all
	Operation string // encode | remux | audio | subtitles
	Codec     string // video kodek zdroje
	MinHeight int
	MaxHeight int
	Surround  *bool
	Client    string // klient, pro kterého server dnes nehraje přímo
	Priority  string
	Search    string
	Page      int
	PerPage   int
}

// OptimizeCounts jsou počty souborů podle akce a priority (bez filtru akce).
type OptimizeCounts struct {
	Total    int            `json:"total"`
	Action   map[string]int `json:"action"`
	Priority map[string]int `json:"priority"`
	// Seconds: kolik převodu obrazu / zvuku / přebalení by doporučené
	// převody za OptimizeUsageDays ušetřily.
	TranscodeSeconds int64 `json:"transcode_seconds"`
	AudioSeconds     int64 `json:"transcode_audio_seconds"`
	RemuxSeconds     int64 `json:"remux_seconds"`
	SizeBytes        int64 `json:"size_bytes"`
}

// OptimizeList je stránka seznamu.
type OptimizeList struct {
	Items      []OptimizeItem `json:"items"`
	Total      int            `json:"total"`
	Page       int            `json:"page"`
	PerPage    int            `json:"per_page"`
	Counts     OptimizeCounts `json:"counts"`
	UsageDays  int            `json:"usage_days"`
	Clients    []string       `json:"clients"`
	Incomplete int            `json:"incomplete"`
}

// Analyze projde soubory podle filtru a vrátí všechna doporučení (bez stránkování).
func (o *Optimization) Analyze(ctx context.Context, q OptimizeQuery) ([]OptimizeItem, error) {
	media, err := o.store.ListOptimizeMedia(ctx, storage.OptimizeFilter{LibraryID: q.LibraryID, ShowID: q.ShowID, MediaIDs: q.MediaIDs})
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
	out := make([]OptimizeItem, 0, len(media))
	for _, m := range media {
		p := profiles.For(m.Kind, m.LibraryID, m.ShowID)
		if q.Goal != "" {
			p.Goal = q.Goal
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
		out = append(out, item)
	}
	return out, nil
}

// MediaVersion je otisk verze souboru: velikost a čas změny.
func MediaVersion(mf model.MediaFile) string {
	v := fmt.Sprintf("%d", mf.SizeBytes)
	if mf.ModTime != nil {
		v += "@" + fmt.Sprintf("%d", mf.ModTime.Unix())
	}
	return v
}

// matches ověří filtry kromě akce.
func (q OptimizeQuery) matches(it OptimizeItem) bool {
	if q.Kind != "" && it.Kind != q.Kind {
		return false
	}
	if q.Codec != "" && deref(it.VideoCodec) != q.Codec {
		return false
	}
	h := 0
	if it.Height != nil {
		h = *it.Height
	}
	if q.MinHeight > 0 && h < q.MinHeight || q.MaxHeight > 0 && h > q.MaxHeight {
		return false
	}
	if q.Surround != nil && it.Surround != *q.Surround {
		return false
	}
	if q.Client != "" && it.Plan.Before[q.Client] == stream.ModeDirect {
		return false
	}
	if q.Priority != "" && string(it.Plan.Priority) != q.Priority {
		return false
	}
	if q.Operation != "" && !hasOperation(it.Plan, q.Operation) {
		return false
	}
	if s := strings.ToLower(strings.TrimSpace(q.Search)); s != "" &&
		!strings.Contains(strings.ToLower(it.Title), s) && !strings.Contains(strings.ToLower(it.FilePath), s) {
		return false
	}
	return true
}

func (q OptimizeQuery) matchesAction(it OptimizeItem) bool {
	switch q.Action {
	case "", "todo":
		return it.Plan.Action != optimize.ActionNone
	case "all":
		return true
	default:
		return string(it.Plan.Action) == q.Action
	}
}

// hasOperation: encode (nové kódování obrazu), remux (jen obal), audio
// (nová nebo převedená zvuková stopa), subtitles (titulky do MP4 či vedle).
func hasOperation(p optimize.Plan, op string) bool {
	switch op {
	case "encode":
		return p.Video.Op == optimize.OpEncode
	case "remux":
		if p.Video.Op == optimize.OpEncode {
			return false
		}
		for _, a := range p.Audio {
			if a.Op != optimize.OpCopy {
				return false
			}
		}
		return true
	case "audio":
		for _, a := range p.Audio {
			if a.Op != optimize.OpCopy {
				return true
			}
		}
		return slices.Contains(p.Reasons, optimize.ReasonAudioOrder)
	case "subtitles":
		return len(p.Subtitles) > 0
	}
	return true
}

var actionRank = map[optimize.Action]int{optimize.ActionConvert: 0, optimize.ActionOptional: 1, optimize.ActionReview: 2, optimize.ActionNone: 3}
var priorityRank = map[optimize.Priority]int{optimize.PriorityTranscode: 0, optimize.PriorityAudio: 1, optimize.PriorityRemux: 2, optimize.PrioritySpace: 3, optimize.PriorityNone: 4}

// sortItems: nejdřív doporučené převody, v nich podle toho, co server dnes
// dělá (převod obrazu > zvuku > přebalení > jen místo), pak podle ušetřených
// sekund z historie a nakonec podle velikosti souboru.
func sortItems(items []OptimizeItem) {
	slices.SortStableFunc(items, func(a, b OptimizeItem) int {
		return cmp.Or(
			cmp.Compare(actionRank[a.Plan.Action], actionRank[b.Plan.Action]),
			cmp.Compare(priorityRank[a.Plan.Priority], priorityRank[b.Plan.Priority]),
			cmp.Compare(b.Usage.TranscodeSeconds, a.Usage.TranscodeSeconds),
			cmp.Compare(b.Usage.AudioSeconds, a.Usage.AudioSeconds),
			cmp.Compare(b.Usage.RemuxSeconds, a.Usage.RemuxSeconds),
			cmp.Compare(b.SizeBytes, a.SizeBytes),
			strings.Compare(a.FilePath, b.FilePath),
		)
	})
}

// Filter vybere a seřadí doporučení podle filtrů (včetně akce).
func (q OptimizeQuery) Filter(items []OptimizeItem) []OptimizeItem {
	out := []OptimizeItem{}
	for _, it := range items {
		if q.matches(it) && q.matchesAction(it) {
			out = append(out, it)
		}
	}
	sortItems(out)
	return out
}

// List vrátí stránku doporučení s počty.
func (o *Optimization) List(ctx context.Context, q OptimizeQuery) (*OptimizeList, error) {
	if q.Goal != "" && q.Goal != optimize.GoalCompat && q.Goal != optimize.GoalSpace && q.Goal != optimize.GoalBoth {
		return nil, fmt.Errorf("%w: neznámý cíl %q", ErrInvalid, q.Goal)
	}
	all, err := o.Analyze(ctx, q)
	if err != nil {
		return nil, err
	}
	counts := OptimizeCounts{Action: map[string]int{}, Priority: map[string]int{}}
	incomplete := 0
	for _, it := range all {
		if !q.matches(it) {
			continue
		}
		counts.Total++
		counts.Action[string(it.Plan.Action)]++
		if it.Plan.Action == optimize.ActionConvert {
			counts.Priority[string(it.Plan.Priority)]++
			counts.TranscodeSeconds += it.Usage.TranscodeSeconds
			counts.AudioSeconds += it.Usage.AudioSeconds
			counts.RemuxSeconds += it.Usage.RemuxSeconds
			counts.SizeBytes += it.SizeBytes
		}
		if it.Plan.Incomplete && it.Plan.Action != optimize.ActionNone {
			incomplete++
		}
	}
	items := q.Filter(all)
	jobs, err := o.store.ActiveOptimizeJobs(ctx)
	if err != nil {
		return nil, err
	}
	perPage := q.PerPage
	if perPage <= 0 {
		perPage = 50
	}
	perPage = min(perPage, 200)
	page := max(q.Page, 1)
	from := min((page-1)*perPage, len(items))
	to := min(from+perPage, len(items))
	for i := from; i < to; i++ {
		if j, ok := jobs[items[i].MediaID]; ok {
			items[i].Job = &JobBrief{ID: j.ID, State: j.State, Progress: j.Progress}
		}
	}
	return &OptimizeList{Items: items[from:to], Total: len(items), Page: page, PerPage: perPage, Counts: counts,
		UsageDays: OptimizeUsageDays, Clients: optimize.ClientKeys(), Incomplete: incomplete}, nil
}
