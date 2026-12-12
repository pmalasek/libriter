// Package model obsahuje typy videoknihovny Sceniter. JSON tvary zrcadlí
// sceniter-shared/src/types.ts.
package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Stavy spárování titulu se zdrojem metadat.
const (
	MatchUnmatched = "unmatched" // nespárováno – čeká na ruční zásah
	MatchAuto      = "auto"      // spárováno automaticky po skenu
	MatchManual    = "manual"    // spárováno ručně – scanner ho nepřepíše
	MatchIgnored   = "ignored"   // admin nechce párovat
)

// Druhy titulů v API (watchlist, hodnocení, rozkoukanost).
const (
	KindMovie = "movie"
	KindShow  = "show"
	// ImageManual je hodnota PosterSource/BackdropSource u obrázku nahraného editorem.
	ImageManual = "manual"
	KindEpisode = "episode"
)

// Ruční poměr stran titulu (Movie.AspectRatio, Show.AspectRatio).
const (
	AspectRatio43  = "4:3"
	AspectRatio169 = "16:9"
)

// ValidAspectRatio řekne, jestli jde o podporovaný ruční poměr stran.
func ValidAspectRatio(s string) bool { return s == AspectRatio43 || s == AspectRatio169 }

// Library je knihovna: podsložka VIDEO_ROOT s typem obsahu a zdrojem metadat.
type Library struct {
	ID   uuid.UUID `json:"id"`
	Dir  string    `json:"dir"`
	Name string    `json:"name"`
	// Kind je KindMovie nebo KindShow.
	Kind string `json:"kind"`
	// Language je jazyk metadat (ISO 639-1).
	Language string `json:"language"`
	// Provider je jméno pluginu, se kterým se tituly párují automaticky.
	Provider *string `json:"provider,omitempty"`
	// Icon je název ikony v menu (vybírá se z nabídky webu); nil = podle typu.
	Icon      *string   `json:"icon,omitempty"`
	Position  int       `json:"position"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	// ItemCount je počet filmů nebo seriálů se soubory.
	ItemCount int `json:"item_count"`
	// CoverPath je obrázek, který knihovnu zastupuje na rozcestníku (pozadí
	// nebo plakát nejlépe hodnoceného titulu); CoverUpdatedAt obchází cache.
	CoverPath      *string    `json:"cover_path,omitempty"`
	CoverUpdatedAt *time.Time `json:"cover_updated_at,omitempty"`
}

// Role osob u titulu.
const (
	RoleCast     = "cast"
	RoleDirector = "director"
	RoleWriter   = "writer"
	RoleCreator  = "creator"
)

// Credit je osoba z obsazení nebo štábu titulu.
type Credit struct {
	PersonID    uuid.UUID `json:"person_id"`
	Name        string    `json:"name"`
	Role        string    `json:"role"` // RoleCast | RoleDirector | RoleWriter | RoleCreator
	Character   string    `json:"character,omitempty"`
	ProfilePath *string   `json:"profile_path,omitempty"`
	// UpdatedAt osoby – obchází cache fotky po změně.
	UpdatedAt *time.Time `json:"updated_at,omitempty"`

	// Jen při zápisu ze zdroje metadat (do JSON nejdou): ID osoby u zdroje
	// a už stažená fotka v SCENITER_IMAGE_ROOT.
	ProviderID string `json:"-"`
	ImagePath  string `json:"-"`
}

// Person je osoba z obsazení nebo štábu.
type Person struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Provider    *string   `json:"-"`
	ProviderID  *string   `json:"-"`
	ProfilePath *string   `json:"profile_path,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// PersonCredit je jedna položka filmografie osoby: film nebo seriál
// v knihovně a role v něm.
type PersonCredit struct {
	// Roles jsou role osoby v titulu (např. režie i scénář), v pořadí ze zdroje.
	Roles     []string `json:"roles"`
	Character string   `json:"character,omitempty"`
	Movie     *Movie   `json:"movie,omitempty"`
	Show      *Show    `json:"show,omitempty"`
}

// PersonDetail je osoba s filmografií z knihovny.
type PersonDetail struct {
	Person
	Credits []PersonCredit `json:"credits"`
}

// Movie je film v knihovně.
type Movie struct {
	ID            uuid.UUID         `json:"id"`
	LibraryID     uuid.UUID         `json:"library_id"`
	Title         string            `json:"title"`
	OriginalTitle *string           `json:"original_title,omitempty"`
	Year          *int              `json:"year,omitempty"`
	Overview      *string           `json:"overview,omitempty"`
	Tagline       *string           `json:"tagline,omitempty"`
	RuntimeMin    *int              `json:"runtime_min,omitempty"`
	MetaProvider  *string           `json:"meta_provider,omitempty"`
	MetaID        *string           `json:"meta_id,omitempty"`
	ExternalIDs   map[string]string `json:"external_ids"`
	PosterPath    *string           `json:"poster_path,omitempty"`
	BackdropPath  *string           `json:"backdrop_path,omitempty"`
	// PosterSource/BackdropSource: "" = ze zdroje metadat, ImageManual = nahrál editor.
	PosterSource   string `json:"poster_source,omitempty"`
	BackdropSource string `json:"backdrop_source,omitempty"`
	Rating         *int   `json:"rating,omitempty"`
	// AspectRatio je ruční poměr stran pro přehrávač; nil = podle souboru.
	AspectRatio *string `json:"aspect_ratio,omitempty"`
	// Credits jsou obsazení a štáb – vyplněné jen v detailu, ve výpisech prázdné.
	Credits    []Credit `json:"credits"`
	Genres     []string `json:"genres"`
	MatchState string   `json:"match_state"`
	// MatchAttemptedAt je čas posledního nepovedeného automatického párování.
	MatchAttemptedAt *time.Time `json:"match_attempted_at,omitempty"`
	SourceKey        string     `json:"source_key"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	// LatestFileAt je čas změny (mtime) nejnovějšího souboru filmu (bez
	// souborů = CreatedAt); podle něj se řadí „added“ a počítá štítek Nové.
	LatestFileAt time.Time `json:"latest_file_at"`

	// Odvozené pro výpisy: délka hlavního souboru a jeho ID.
	DurationSec *float64   `json:"duration_sec,omitempty"`
	MediaID     *uuid.UUID `json:"media_id,omitempty"`
	// VideoWidth/VideoHeight jsou největší rozměry obrazu ze souborů filmu
	// (štítek 4K na kartách); nil = soubor ještě nebyl prozkoumán.
	VideoWidth  *int `json:"video_width,omitempty"`
	VideoHeight *int `json:"video_height,omitempty"`
}

// Show je seriál.
type Show struct {
	ID            uuid.UUID         `json:"id"`
	LibraryID     uuid.UUID         `json:"library_id"`
	Title         string            `json:"title"`
	OriginalTitle *string           `json:"original_title,omitempty"`
	Year          *int              `json:"year,omitempty"`
	Overview      *string           `json:"overview,omitempty"`
	Status        *string           `json:"status,omitempty"`
	MetaProvider  *string           `json:"meta_provider,omitempty"`
	MetaID        *string           `json:"meta_id,omitempty"`
	ExternalIDs   map[string]string `json:"external_ids"`
	PosterPath    *string           `json:"poster_path,omitempty"`
	BackdropPath  *string           `json:"backdrop_path,omitempty"`
	// PosterSource/BackdropSource: "" = ze zdroje metadat, ImageManual = nahrál editor.
	PosterSource   string `json:"poster_source,omitempty"`
	BackdropSource string `json:"backdrop_source,omitempty"`
	Rating         *int   `json:"rating,omitempty"`
	// AspectRatio je ruční poměr stran pro přehrávač; nil = podle souboru.
	AspectRatio *string `json:"aspect_ratio,omitempty"`
	// Credits jsou obsazení a štáb – vyplněné jen v detailu, ve výpisech prázdné.
	Credits    []Credit `json:"credits"`
	Genres     []string `json:"genres"`
	MatchState string   `json:"match_state"`
	// MatchAttemptedAt je čas posledního nepovedeného automatického párování.
	MatchAttemptedAt *time.Time `json:"match_attempted_at,omitempty"`
	SourceKey        string     `json:"source_key"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`

	// Odvozené pro výpisy.
	SeasonCount  int `json:"season_count"`
	EpisodeCount int `json:"episode_count"`
	// LatestEpisodeAt je čas změny (mtime) nejnovějšího souboru dílu (bez
	// souborů = CreatedAt); podle něj se řadí „added“ a počítá štítek Nové.
	LatestEpisodeAt time.Time `json:"latest_episode_at"`
	// VideoWidth/VideoHeight jsou největší rozměry obrazu přes soubory dílů.
	VideoWidth  *int `json:"video_width,omitempty"`
	VideoHeight *int `json:"video_height,omitempty"`
}

// Season je řada seriálu.
type Season struct {
	ID         uuid.UUID `json:"id"`
	ShowID     uuid.UUID `json:"show_id"`
	Number     int       `json:"number"`
	Title      *string   `json:"title,omitempty"`
	Overview   *string   `json:"overview,omitempty"`
	PosterPath *string   `json:"poster_path,omitempty"`
	Episodes   []Episode `json:"episodes"`
}

// Episode je díl seriálu.
type Episode struct {
	ID         uuid.UUID `json:"id"`
	SeasonID   uuid.UUID `json:"season_id"`
	ShowID     uuid.UUID `json:"show_id"`
	Season     int       `json:"season"`
	Number     int       `json:"number"`
	Title      *string   `json:"title,omitempty"`
	Overview   *string   `json:"overview,omitempty"`
	AirDate    *string   `json:"air_date,omitempty"`
	StillPath  *string   `json:"still_path,omitempty"`
	RuntimeMin *int      `json:"runtime_min,omitempty"`
	CreatedAt  time.Time `json:"created_at"`

	// Odvozené: hlavní soubor dílu a název seriálu (pro výpisy napříč seriály).
	DurationSec *float64   `json:"duration_sec,omitempty"`
	MediaID     *uuid.UUID `json:"media_id,omitempty"`
	ShowTitle   string     `json:"show_title,omitempty"`
	// ShowBackdropPath je pozadí seriálu – náhrada za chybějící obrázek dílu.
	ShowBackdropPath *string `json:"show_backdrop_path,omitempty"`
}

// MediaFile je fyzický soubor s videem.
type MediaFile struct {
	ID           uuid.UUID  `json:"id"`
	MovieID      *uuid.UUID `json:"movie_id,omitempty"`
	EpisodeID    *uuid.UUID `json:"episode_id,omitempty"`
	FilePath     string     `json:"file_path"`
	SizeBytes    int64      `json:"size_bytes"`
	ModTime      *time.Time `json:"-"`
	Container    *string    `json:"container,omitempty"`
	DurationSec  *float64   `json:"duration_sec,omitempty"`
	Bitrate      *int64     `json:"bitrate,omitempty"`
	VideoCodec   *string    `json:"video_codec,omitempty"`
	VideoProfile *string    `json:"video_profile,omitempty"`
	Width        *int       `json:"width,omitempty"`
	Height       *int       `json:"height,omitempty"`
	PixFmt       *string    `json:"pix_fmt,omitempty"`
	ProbedAt     *time.Time `json:"probed_at,omitempty"`
	ProbeError   *string    `json:"probe_error,omitempty"`
	// ProbeVersion 2 = soubor má podrobné údaje níže (migrace 016).
	ProbeVersion  int                `json:"probe_version"`
	SampleAspect  *string            `json:"sample_aspect,omitempty"`
	ColorTransfer *string            `json:"color_transfer,omitempty"`
	Rotation      *int               `json:"rotation,omitempty"`
	FrameRate     *string            `json:"frame_rate,omitempty"`
	FieldOrder    *string            `json:"field_order,omitempty"`
	Streams       []Stream           `json:"streams"`
	Subtitles     []ExternalSubtitle `json:"external_subtitles"`
}

// Stream je stopa v souboru (podle ffprobe).
type Stream struct {
	Index     int     `json:"index"`
	Kind      string  `json:"kind"` // video | audio | subtitle
	Codec     *string `json:"codec,omitempty"`
	Language  *string `json:"language,omitempty"`
	Title     *string `json:"title,omitempty"`
	Channels  *int    `json:"channels,omitempty"`
	IsDefault bool    `json:"is_default"`
	IsForced  bool    `json:"is_forced"`
	// Profile je profil kodeku (DTS-HD MA, E-AC-3 s Atmosem…).
	Profile       *string `json:"profile,omitempty"`
	ChannelLayout *string `json:"channel_layout,omitempty"`
	// IsComment a IsVisualImpaired: komentář režiséra, audiopopis.
	IsComment        bool `json:"is_comment,omitempty"`
	IsVisualImpaired bool `json:"is_visual_impaired,omitempty"`
}

// ExternalSubtitle je soubor titulků vedle videa.
type ExternalSubtitle struct {
	ID       uuid.UUID `json:"id"`
	FilePath string    `json:"-"`
	Language *string   `json:"language,omitempty"`
	Format   string    `json:"format"`
	IsForced bool      `json:"is_forced"`
}

// WatchProgress je rozkoukanost filmu nebo dílu uživatelem.
type WatchProgress struct {
	MovieID     *uuid.UUID `json:"movie_id,omitempty"`
	EpisodeID   *uuid.UUID `json:"episode_id,omitempty"`
	MediaID     *uuid.UUID `json:"media_id,omitempty"`
	PositionSec float64    `json:"position_sec"`
	DurationSec *float64   `json:"duration_sec,omitempty"`
	Completed   bool       `json:"completed"`
	RecordedAt  time.Time  `json:"recorded_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// ContinueItem je položka „Pokračovat ve sledování“: rozkoukaný film,
// rozkoukaný díl, nebo další díl po dokoukaném.
type ContinueItem struct {
	Kind     string         `json:"kind"` // movie | episode
	Movie    *Movie         `json:"movie,omitempty"`
	Episode  *Episode       `json:"episode,omitempty"`
	Show     *Show          `json:"show,omitempty"`
	Progress *WatchProgress `json:"progress,omitempty"`
	// Next je true u dalšího dílu, který uživatel ještě nezačal.
	Next bool `json:"next"`
}

// UserState je vztah uživatele k titulu (detail filmu nebo seriálu).
type UserState struct {
	InWatchlist bool           `json:"in_watchlist"`
	Rating      *int           `json:"rating,omitempty"`
	Progress    *WatchProgress `json:"progress,omitempty"`
}

// UnmarshalCredits čte starý sloupec credits_json (jen pro přenos do
// sc_credits, viz storage.BackfillCredits).
func UnmarshalCredits(s *string) []Credit {
	out := []Credit{}
	if s == nil || *s == "" {
		return out
	}
	_ = json.Unmarshal([]byte(*s), &out)
	return out
}

// MarshalExternalIDs a UnmarshalExternalIDs převádí ID u jiných databází do
// sloupce external_ids_json.
func MarshalExternalIDs(ids map[string]string) *string {
	if len(ids) == 0 {
		return nil
	}
	b, err := json.Marshal(ids)
	if err != nil {
		return nil
	}
	s := string(b)
	return &s
}

func UnmarshalExternalIDs(s *string) map[string]string {
	out := map[string]string{}
	if s == nil || *s == "" {
		return out
	}
	_ = json.Unmarshal([]byte(*s), &out)
	return out
}
