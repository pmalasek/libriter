package service

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/storage"
)

// surroundMovie založí film se souborem, který má stopu AC3 5.1 (index 1).
func (e *env) surroundMovie(t *testing.T, title string) (movieID, mediaID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	id, err := e.store.EnsureMovie(ctx, storage.MovieKey{LibraryID: e.movieLib, SourceKey: "Filmy/" + title, Title: title})
	if err != nil {
		t.Fatal(err)
	}
	codec, ac3, ch := "h264", "ac3", 6
	mid, err := e.store.SaveMedia(ctx, storage.SaveMediaInput{FilePath: "Filmy/" + title + ".mkv", MovieID: &id,
		SizeBytes: 1000, ModTime: time.Now(), Probe: &storage.Probe{DurationSec: 6000, Container: "matroska",
			VideoCodec: "h264", Streams: []model.Stream{
				{Index: 0, Kind: "video", Codec: &codec},
				{Index: 1, Kind: "audio", Codec: &ac3, Channels: &ch, IsDefault: true},
			}}})
	if err != nil {
		t.Fatal(err)
	}
	return id, mid
}

func TestPlaybackStatsCountsOnePlayAcrossModes(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	movieID, mediaID := e.surroundMovie(t, "Pelíšky")
	playID := uuid.NewString()
	audio := 1
	event := func(secs int, mode, reason string, out *AudioOut) ProgressRequest {
		ev := uuid.New()
		return ProgressRequest{MovieID: &movieID, MediaID: &mediaID, PositionSec: 100, DurationSec: 6000,
			WatchedSeconds: secs, EventID: &ev, PlayID: playID, Client: "Google_TV", ClientVersion: "1.3.1",
			Mode: mode, ModeReason: reason, AudioIndex: &audio, AudioOut: out}
	}
	save := func(req ProgressRequest) {
		t.Helper()
		if err := e.lib.SaveProgress(ctx, e.userID, req); err != nil {
			t.Fatal(err)
		}
	}

	// 20 s přímo s 5.1, pak chyba přehrávače a 40 s s převodem zvuku na stereo.
	save(event(20, "direct", "server", &AudioOut{Codec: "ac3", Channels: 6}))
	if err := e.lib.RecordPlaybackError(ctx, e.userID, PlaybackErrorRequest{PlayID: playID, MovieID: &movieID,
		MediaID: &mediaID, Client: "google_tv", Mode: "direct", Code: "escalate"}); err != nil {
		t.Fatal(err)
	}
	later := event(40, "transcode_audio", "client_error", &AudioOut{Codec: "aac", Channels: 2})
	save(later)
	// Opakovaná událost (stejné event_id) nic nepřičte.
	if err := e.lib.SaveProgress(ctx, e.userID, later); err == nil {
		t.Fatal("opakovaná událost prošla")
	}
	// Pauza / otevření detailu (0 s) a ruční „zhlédnuto“ čas nepřidají.
	save(event(0, "transcode_audio", "client_error", nil))
	if err := e.lib.MarkWatched(ctx, e.userID, model.KindMovie, movieID, true); err != nil {
		t.Fatal(err)
	}

	stats, err := e.watching().PlaybackStats(ctx, 30, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats.Clients) != 1 {
		t.Fatalf("klienti %+v", stats.Clients)
	}
	c := stats.Clients[0]
	if c.Client != "google_tv" || c.Plays != 1 || c.Seconds != 60 || c.Modes.Direct != 20 ||
		c.Modes.TranscodeAudio != 40 || c.AfterError != 40 || c.Escalated != 1 || c.FailedStarts != 0 {
		t.Fatalf("souhrn %+v", c)
	}
	if c.SurroundAvailable != 60 || c.SurroundDelivered != 20 {
		t.Fatalf("5.1: k dispozici %d, doručeno %d", c.SurroundAvailable, c.SurroundDelivered)
	}
	if stats.Total.Plays != 1 || stats.Total.Seconds != 60 {
		t.Fatalf("celkem %+v", stats.Total)
	}
	if len(stats.Files) != 1 || stats.Files[0].AudioSeconds != 40 || stats.Files[0].Title != "Pelíšky" {
		t.Fatalf("soubory %+v", stats.Files)
	}

	// Jiná knihovna: nic.
	other := e.showLib
	if s, err := e.watching().PlaybackStats(ctx, 30, &other); err != nil || len(s.Clients) != 0 {
		t.Fatalf("filtr knihovny: %+v, %v", s, err)
	}
}

func TestPlaybackStatsFailedStartAndLegacyClient(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	movieID, mediaID := e.movie(t, "Vesničko má")

	// Nezdařený start: chyba bez jediné sekundy.
	if err := e.lib.RecordPlaybackError(ctx, e.userID, PlaybackErrorRequest{PlayID: uuid.NewString(),
		MovieID: &movieID, MediaID: &mediaID, Client: "web_firefox", Mode: "transcode", Code: "failed"}); err != nil {
		t.Fatal(err)
	}
	// Starší klient bez kontextu, se souborem jiného filmu: soubor se nepřiřadí.
	_, foreign := e.movie(t, "Jiný film")
	if err := e.lib.SaveProgress(ctx, e.userID, ProgressRequest{MovieID: &movieID, MediaID: &foreign,
		PositionSec: 50, WatchedSeconds: 30}); err != nil {
		t.Fatal(err)
	}
	// Neznámý klient a nesmyslný režim se uloží jako „unknown“.
	if err := e.lib.SaveProgress(ctx, e.userID, ProgressRequest{MovieID: &movieID, MediaID: &mediaID,
		PositionSec: 60, WatchedSeconds: 10, PlayID: uuid.NewString(), Client: "<script>", Mode: "fast"}); err != nil {
		t.Fatal(err)
	}

	stats, err := e.watching().PlaybackStats(ctx, 30, nil)
	if err != nil {
		t.Fatal(err)
	}
	byClient := map[string]PlaybackClientStats{}
	for _, c := range stats.Clients {
		byClient[c.Client] = c
	}
	if c := byClient["web_firefox"]; c.FailedStarts != 1 || c.Plays != 0 {
		t.Fatalf("firefox %+v", c)
	}
	if c := byClient["unknown"]; c.Plays != 2 || c.Seconds != 40 || c.Modes.Unknown != 40 {
		t.Fatalf("unknown %+v", c)
	}
	var media *string
	if err := e.conn.QueryRow(`SELECT media_file_id FROM sc_playback WHERE play_id LIKE 'legacy:%'`).Scan(&media); err != nil || media != nil {
		t.Fatalf("cizí soubor u přehrání: %v, %v", media, err)
	}

	// Neplatné hlášení chyby se odmítne.
	if err := e.lib.RecordPlaybackError(ctx, e.userID, PlaybackErrorRequest{PlayID: "x", MovieID: &movieID, Code: "failed"}); err == nil {
		t.Fatal("neplatné play_id prošlo")
	}
}
