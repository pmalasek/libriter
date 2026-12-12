package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"mediater/internal/sceniter/storage"
	"mediater/internal/sceniter/stream"
)

// Klienti, jak je rozliší přehrávač. Profil kodeků (web, safari, tvos,
// androidtv) je jiná věc – telefon s Androidem má profil „androidtv“.
var playbackClients = []string{
	"google_tv", "android", "apple_tv", "ios",
	"web_chrome", "web_edge", "web_firefox", "web_safari", "web_other",
}

var playbackModes = []string{stream.ModeDirect, stream.ModeRemux, stream.ModeTranscodeAudio, stream.ModeTranscode}

// Důvody režimu: server (rozhodl server), client_error (přehrávač po chybě
// vyžádal dražší režim).
var playbackReasons = []string{"server", "client_error", "audio_fallback"}

// Kódy chyb přehrávače: escalate (přechod na dražší režim), failed
// (přehrání se nepodařilo), busy (server nemá volný převod).
var playbackErrorCodes = []string{"escalate", "failed", "busy"}

func oneOf(v string, allowed []string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if slices.Contains(allowed, v) {
		return v
	}
	return "unknown"
}

// cleanVersion ponechá z verze klienta jen bezpečné znaky (nikdy celý
// User-Agent): číslice, písmena, tečku, pomlčku, plus a mezeru.
func cleanVersion(v string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(v) {
		if b.Len() >= 32 {
			break
		}
		if r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || strings.ContainsRune(".-+ ", r) {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

// cleanPlayID přijme jen ID ve tvaru UUID (vytváří ho klient).
func cleanPlayID(id string) string {
	u, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return ""
	}
	return u.String()
}

// AudioOut je zvuk, který klient podle rozhodnutí o přehrávání dostal.
type AudioOut struct {
	Codec    string `json:"codec"`
	Channels int    `json:"channels"`
}

// playbackContext sestaví kontext přehrání ze zápisu pozice; nil = klient
// ho neposlal (starší verze).
func (r ProgressRequest) playbackContext() *storage.PlaybackContext {
	id := cleanPlayID(r.PlayID)
	if id == "" {
		return nil
	}
	pc := &storage.PlaybackContext{
		PlayID:        id,
		Client:        oneOf(r.Client, playbackClients),
		ClientVersion: cleanVersion(r.ClientVersion),
		Mode:          oneOf(r.Mode, playbackModes),
		Reason:        oneOf(r.ModeReason, playbackReasons),
	}
	if r.AudioIndex != nil && *r.AudioIndex >= 0 && *r.AudioIndex < 1000 {
		idx := *r.AudioIndex
		pc.AudioIndex = &idx
	}
	if r.AudioOut != nil {
		pc.DeliveredCodec = cleanVersion(r.AudioOut.Codec)
		if r.AudioOut.Channels > 0 && r.AudioOut.Channels <= 16 {
			pc.DeliveredChannels = r.AudioOut.Channels
		}
	}
	return pc
}

// PlaybackErrorRequest je hlášení chyby z přehrávače.
type PlaybackErrorRequest struct {
	PlayID        string     `json:"play_id"`
	MovieID       *uuid.UUID `json:"movie_id"`
	EpisodeID     *uuid.UUID `json:"episode_id"`
	MediaID       *uuid.UUID `json:"media_id"`
	Client        string     `json:"client"`
	ClientVersion string     `json:"client_version"`
	Mode          string     `json:"mode"`
	Code          string     `json:"code"`
}

// RecordPlaybackError zapíše chybu přehrávače do statistik.
func (l *Library) RecordPlaybackError(ctx context.Context, userID uuid.UUID, req PlaybackErrorRequest) error {
	id := cleanPlayID(req.PlayID)
	if id == "" {
		return fmt.Errorf("%w: play_id musí být UUID", ErrInvalid)
	}
	if (req.MovieID == nil) == (req.EpisodeID == nil) {
		return fmt.Errorf("%w: zadejte právě jedno z movie_id a episode_id", ErrInvalid)
	}
	code := oneOf(req.Code, playbackErrorCodes)
	if code == "unknown" {
		return fmt.Errorf("%w: neznámý kód chyby", ErrInvalid)
	}
	mode := oneOf(req.Mode, playbackModes)
	return l.store.RecordPlaybackError(ctx, userID, storage.PlaybackError{
		PlayID: id, MovieID: req.MovieID, EpisodeID: req.EpisodeID, MediaID: req.MediaID,
		Client: oneOf(req.Client, playbackClients), ClientVersion: cleanVersion(req.ClientVersion),
		Mode: mode, Code: code, At: time.Now(),
	})
}

// PlaybackModes jsou sekundy po režimech.
type PlaybackModes struct {
	Direct         int64 `json:"direct"`
	Remux          int64 `json:"remux"`
	TranscodeAudio int64 `json:"transcode_audio"`
	Transcode      int64 `json:"transcode"`
	Unknown        int64 `json:"unknown"`
}

func (m *PlaybackModes) add(mode string, secs int64) {
	switch mode {
	case stream.ModeDirect:
		m.Direct += secs
	case stream.ModeRemux:
		m.Remux += secs
	case stream.ModeTranscodeAudio:
		m.TranscodeAudio += secs
	case stream.ModeTranscode:
		m.Transcode += secs
	default:
		m.Unknown += secs
	}
}

// PlaybackClientStats je souhrn jednoho klienta (nebo všech: client „all“).
type PlaybackClientStats struct {
	Client  string        `json:"client"`
	Plays   int           `json:"plays"`
	Seconds int64         `json:"seconds"`
	Modes   PlaybackModes `json:"modes"`
	// AfterError: sekundy v režimu, který přehrávač vyžádal po chybě.
	AfterError   int64 `json:"after_error_seconds"`
	FailedStarts int   `json:"failed_starts"`
	Escalated    int   `json:"escalated_plays"`
	// Sekundy souborů s 5.1 a z nich sekundy, kdy klient 5.1 dostal.
	SurroundAvailable int64 `json:"surround_available_seconds"`
	SurroundDelivered int64 `json:"surround_delivered_seconds"`
}

// PlaybackFile je soubor, který se přehrával přes server.
type PlaybackFile struct {
	MediaID          uuid.UUID  `json:"media_id"`
	FilePath         string     `json:"file_path"`
	Kind             string     `json:"kind"`
	MovieID          *uuid.UUID `json:"movie_id,omitempty"`
	ShowID           *uuid.UUID `json:"show_id,omitempty"`
	EpisodeID        *uuid.UUID `json:"episode_id,omitempty"`
	Title            string     `json:"title"`
	Year             *int       `json:"year,omitempty"`
	Season           *int       `json:"season,omitempty"`
	Episode          *int       `json:"episode,omitempty"`
	Plays            int        `json:"plays"`
	Seconds          int64      `json:"seconds"`
	TranscodeSeconds int64      `json:"transcode_seconds"`
	AudioSeconds     int64      `json:"transcode_audio_seconds"`
	RemuxSeconds     int64      `json:"remux_seconds"`
	Clients          []string   `json:"clients"`
}

// PlaybackStats je přehled pro kartu Zařízení.
type PlaybackStats struct {
	Days    int                   `json:"days"`
	Total   PlaybackClientStats   `json:"total"`
	Clients []PlaybackClientStats `json:"clients"`
	Files   []PlaybackFile        `json:"files"`
}

// playbackFileFromUsage převede řádek úložiště na odpověď API.
func playbackFileFromUsage(u storage.PlaybackFileUsage) PlaybackFile {
	f := PlaybackFile{MediaID: u.MediaID, FilePath: u.FilePath, MovieID: u.MovieID, ShowID: u.ShowID,
		EpisodeID: u.EpisodeID, Year: u.MovieYear, Season: u.Season, Episode: u.Episode, Plays: u.Plays,
		Seconds: u.Seconds, TranscodeSeconds: u.TranscodeSeconds, AudioSeconds: u.AudioSeconds,
		RemuxSeconds: u.RemuxSeconds, Clients: u.Clients}
	if f.Clients == nil {
		f.Clients = []string{}
	}
	switch {
	case u.MovieID != nil:
		f.Kind = "movie"
		if u.MovieTitle != nil {
			f.Title = *u.MovieTitle
		}
	default:
		f.Kind = "episode"
		if u.ShowTitle != nil {
			f.Title = *u.ShowTitle
		}
	}
	return f
}

// PlaybackStats sestaví přehled přehrávání podle klientů za posledních days dní.
func (w *Watching) PlaybackStats(ctx context.Context, days int, libraryID *uuid.UUID) (*PlaybackStats, error) {
	f := storage.PlaybackFilter{Days: days, LibraryID: libraryID}
	modes, err := w.store.PlaybackModeStats(ctx, f)
	if err != nil {
		return nil, err
	}
	counts, err := w.store.PlaybackClientStats(ctx, f)
	if err != nil {
		return nil, err
	}
	files, err := w.store.PlaybackFileStats(ctx, f, 50)
	if err != nil {
		return nil, err
	}

	byClient := map[string]*PlaybackClientStats{}
	get := func(c string) *PlaybackClientStats {
		if s, ok := byClient[c]; ok {
			return s
		}
		s := &PlaybackClientStats{Client: c}
		byClient[c] = s
		return s
	}
	out := &PlaybackStats{Days: days, Total: PlaybackClientStats{Client: "all"}, Clients: []PlaybackClientStats{}, Files: []PlaybackFile{}}
	for _, m := range modes {
		for _, s := range []*PlaybackClientStats{get(m.Client), &out.Total} {
			s.Seconds += m.Seconds
			s.Modes.add(m.Mode, m.Seconds)
			if m.Reason != "server" && m.Reason != "unknown" {
				s.AfterError += m.Seconds
			}
			s.SurroundAvailable += m.SurroundAvailable
			s.SurroundDelivered += m.SurroundDelivered
		}
	}
	for _, c := range counts {
		for _, s := range []*PlaybackClientStats{get(c.Client), &out.Total} {
			s.Plays += c.Plays
			s.FailedStarts += c.FailedStarts
			s.Escalated += c.EscalatedPlay
		}
	}
	for _, s := range byClient {
		out.Clients = append(out.Clients, *s)
	}
	slices.SortFunc(out.Clients, func(a, b PlaybackClientStats) int {
		if a.Seconds != b.Seconds {
			if a.Seconds > b.Seconds {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Client, b.Client)
	})
	for _, u := range files {
		out.Files = append(out.Files, playbackFileFromUsage(u))
	}
	return out, nil
}
