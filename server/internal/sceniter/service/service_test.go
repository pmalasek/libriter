package service

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"mediater/internal/core/config"
	"mediater/internal/core/db"
	"mediater/internal/core/plugin"
	coreservice "mediater/internal/core/service"
	corestorage "mediater/internal/core/storage"
	"mediater/internal/sceniter/migrations"
	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/storage"
)

type env struct {
	conn              *sql.DB
	store             *storage.Store
	lib               *Library
	userID            uuid.UUID
	movieLib, showLib uuid.UUID
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	conn, err := db.Open(ctx, config.DBConfig{Path: filepath.Join(t.TempDir(), "t.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.MigrateModule(ctx, conn, "sceniter", migrations.FS); err != nil {
		t.Fatal(err)
	}
	u, err := coreservice.NewUser(corestorage.New(conn), nil).Create(ctx, "Divák", "divak@example.com", "", "tajneheslo", "reader")
	if err != nil {
		t.Fatal(err)
	}
	store := storage.New(conn)
	movies, err := store.CreateLibrary(ctx, storage.LibraryInput{Dir: "Filmy", Name: "Filmy", Kind: "movie", Language: "cs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	shows, err := store.CreateLibrary(ctx, storage.LibraryInput{Dir: "Seriály", Name: "Seriály", Kind: "show", Language: "cs", Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	return &env{conn: conn, store: store, lib: NewLibrary(store), userID: u.ID, movieLib: movies.ID, showLib: shows.ID}
}

func (e *env) movie(t *testing.T, title string) (movieID, mediaID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	id, err := e.store.EnsureMovie(ctx, storage.MovieKey{LibraryID: e.movieLib, SourceKey: "Filmy/" + title, Title: title})
	if err != nil {
		t.Fatal(err)
	}
	mid, err := e.store.SaveMedia(ctx, storage.SaveMediaInput{FilePath: "Filmy/" + title + ".mkv", MovieID: &id,
		SizeBytes: 1, ModTime: time.Now(), Probe: &storage.Probe{DurationSec: 6000}})
	if err != nil {
		t.Fatal(err)
	}
	return id, mid
}

func (e *env) episode(t *testing.T, show string, season, number int) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	id, err := e.store.EnsureEpisode(ctx, storage.EpisodeKey{LibraryID: e.showLib, ShowKey: "Seriály/" + show, ShowTitle: show, Season: season, Episode: number})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("Seriály", show, uuid.NewString()+".mkv")
	if _, err := e.store.SaveMedia(ctx, storage.SaveMediaInput{FilePath: path, EpisodeID: &id, SizeBytes: 1, ModTime: time.Now()}); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSaveProgressNewerWins(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	movieID, mediaID := e.movie(t, "Pelíšky")

	t0 := time.Now().Add(-time.Hour)
	save := func(pos float64, at time.Time, watched int) error {
		return e.lib.SaveProgress(ctx, e.userID, ProgressRequest{MovieID: &movieID, MediaID: &mediaID,
			PositionSec: pos, DurationSec: 6000, RecordedAt: &at, WatchedSeconds: watched})
	}
	if err := save(600, t0.Add(10*time.Minute), 60); err != nil {
		t.Fatal(err)
	}
	// Starší událost z jiného zařízení pozici nepřepíše, sekundy ale započte.
	if err := save(100, t0, 30); !errors.Is(err, storage.ErrStale) {
		t.Fatalf("starší zápis: %v, chci ErrStale", err)
	}
	p, err := e.store.GetProgress(ctx, e.userID, &movieID, nil)
	if err != nil || p.PositionSec != 600 || p.Completed {
		t.Fatalf("progress %+v, %v", p, err)
	}
	log, _ := e.store.WatchLog(ctx, e.userID, 10)
	total := 0
	for _, d := range log {
		total += d.Seconds
	}
	if total != 90 {
		t.Fatalf("odkoukáno %d s, chci 90", total)
	}

	// 95 % délky = dokoukáno.
	if err := save(5700, t0.Add(20*time.Minute), 0); err != nil {
		t.Fatal(err)
	}
	p, _ = e.store.GetProgress(ctx, e.userID, &movieID, nil)
	if !p.Completed {
		t.Fatal("95 % délky není dokoukané")
	}

	if err := e.lib.SaveProgress(ctx, e.userID, ProgressRequest{PositionSec: 1}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bez titulu: %v", err)
	}
}

func TestSaveProgressDuplicateEvent(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	movieID, _ := e.movie(t, "Amadeus")
	ev := uuid.New()
	req := ProgressRequest{MovieID: &movieID, PositionSec: 10, WatchedSeconds: 10, EventID: &ev, DeviceID: "tv"}
	if err := e.lib.SaveProgress(ctx, e.userID, req); err != nil {
		t.Fatal(err)
	}
	if err := e.lib.SaveProgress(ctx, e.userID, req); !errors.Is(err, storage.ErrDuplicateEvent) {
		t.Fatalf("opakovaná událost: %v", err)
	}
}

func TestShowsSortedByLatestEpisode(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	old := e.episode(t, "Arabela", 1, 1)
	bylo := e.episode(t, "Bylo nebylo", 1, 1)
	fresh := e.episode(t, "Arabela", 1, 2)
	// Záznamy v databázi vznikly v opačném pořadí než soubory na disku:
	// Bylo nebylo má novější created_at seriálu i dílu, ale starší soubor.
	// Rozhodovat musí mtime nejnovějšího souboru, ne created_at záznamu.
	tOld := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	tMid := time.Date(2026, 2, 1, 10, 0, 0, 0, time.UTC)
	tFresh := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	for id, mtime := range map[uuid.UUID]time.Time{old: tOld, bylo: tMid, fresh: tFresh} {
		if _, err := e.conn.ExecContext(ctx, `UPDATE sc_media_files SET mtime = ?2 WHERE episode_id = ?1`, id, mtime); err != nil {
			t.Fatal(err)
		}
	}
	// Druhý soubor u staršího dílu Arabely je ještě novější – bere se max(mtime) přes všechny soubory seriálu.
	tNewest := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	if _, err := e.store.SaveMedia(ctx, storage.SaveMediaInput{
		FilePath: "Seriály/Arabela/s01e01-1080p.mkv", EpisodeID: &old, SizeBytes: 2, ModTime: tNewest,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := e.conn.ExecContext(ctx, `UPDATE sc_shows SET created_at = '2026-01-01 10:00:00' WHERE title = 'Arabela'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.conn.ExecContext(ctx, `UPDATE sc_shows SET created_at = '2026-05-01 10:00:00' WHERE title = 'Bylo nebylo'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.conn.ExecContext(ctx, `UPDATE sc_episodes SET created_at = '2026-01-01 10:00:00' WHERE id IN (?1, ?2)`, old, fresh); err != nil {
		t.Fatal(err)
	}
	if _, err := e.conn.ExecContext(ctx, `UPDATE sc_episodes SET created_at = '2026-05-01 10:00:00' WHERE id = ?1`, bylo); err != nil {
		t.Fatal(err)
	}

	shows, err := e.store.ListShows(ctx, storage.ShowFilter{Sort: "added"})
	if err != nil {
		t.Fatal(err)
	}
	if len(shows) != 2 || shows[0].Title != "Arabela" {
		t.Fatalf("pořadí %+v", shows)
	}
	if !shows[0].LatestEpisodeAt.Equal(tNewest) {
		t.Errorf("latest_episode_at %v, chci %v", shows[0].LatestEpisodeAt, tNewest)
	}
	if !shows[1].LatestEpisodeAt.Equal(tMid) {
		t.Errorf("latest_episode_at druhého seriálu %v, chci %v", shows[1].LatestEpisodeAt, tMid)
	}
	asc, _ := e.store.ListShows(ctx, storage.ShowFilter{Sort: "added", Dir: "asc"})
	if len(asc) != 2 || asc[0].Title != "Bylo nebylo" {
		t.Fatalf("vzestupně %+v", asc)
	}

	// Domovská stránka: police seriálové knihovny má každý seriál jednou,
	// seřazené podle nejnovějšího souboru.
	home, err := e.lib.Home(ctx, e.userID)
	if err != nil {
		t.Fatal(err)
	}
	var row *HomeLibrary
	for i := range home.Libraries {
		if len(home.Libraries[i].Shows) > 0 {
			row = &home.Libraries[i]
		}
	}
	if row == nil || len(row.Shows) != 2 || row.Shows[0].Title != "Arabela" || row.Shows[1].Title != "Bylo nebylo" {
		t.Fatalf("home %+v", row)
	}
}

func TestMoviesSortedByLatestFile(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	pelisky, peliskyMedia := e.movie(t, "Pelíšky")
	amadeus, amadeusMedia := e.movie(t, "Amadeus")

	tOld := time.Date(2024, 5, 10, 8, 0, 0, 0, time.UTC)
	tMid := time.Date(2025, 6, 20, 14, 0, 0, 0, time.UTC)
	tNewest := time.Date(2026, 4, 2, 19, 30, 0, 0, time.UTC)

	if _, err := e.conn.ExecContext(ctx, `UPDATE sc_media_files SET mtime = ?2 WHERE id = ?1`, peliskyMedia, tOld); err != nil {
		t.Fatal(err)
	}
	if _, err := e.conn.ExecContext(ctx, `UPDATE sc_media_files SET mtime = ?2 WHERE id = ?1`, amadeusMedia, tMid); err != nil {
		t.Fatal(err)
	}
	// Amadeus má novější záznam v databázi, Pelíšky ale dostaly novější druhý soubor (4K verzi).
	if _, err := e.conn.ExecContext(ctx, `UPDATE sc_movies SET created_at = '2024-01-01 00:00:00' WHERE id = ?1`, pelisky); err != nil {
		t.Fatal(err)
	}
	if _, err := e.conn.ExecContext(ctx, `UPDATE sc_movies SET created_at = '2026-11-01 00:00:00' WHERE id = ?1`, amadeus); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.SaveMedia(ctx, storage.SaveMediaInput{
		FilePath: "Filmy/Pelíšky 4K.mkv", MovieID: &pelisky, SizeBytes: 2, ModTime: tNewest,
	}); err != nil {
		t.Fatal(err)
	}

	movies, err := e.store.ListMovies(ctx, storage.MovieFilter{Sort: "added"})
	if err != nil {
		t.Fatal(err)
	}
	if len(movies) != 2 || movies[0].Title != "Pelíšky" || movies[1].Title != "Amadeus" {
		t.Fatalf("pořadí filmů %+v", movies)
	}
	if !movies[0].LatestFileAt.Equal(tNewest) {
		t.Errorf("latest_file_at Pelíšků %v, chci %v", movies[0].LatestFileAt, tNewest)
	}
	if !movies[1].LatestFileAt.Equal(tMid) {
		t.Errorf("latest_file_at Amadea %v, chci %v", movies[1].LatestFileAt, tMid)
	}
	// created_at zůstává datem založení záznamu.
	if want := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC); !movies[0].CreatedAt.Equal(want) {
		t.Errorf("created_at Pelíšků %v, chci %v", movies[0].CreatedAt, want)
	}
	if want := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC); !movies[1].CreatedAt.Equal(want) {
		t.Errorf("created_at Amadea %v, chci %v", movies[1].CreatedAt, want)
	}
	detail, err := e.store.GetMovie(ctx, pelisky)
	if err != nil {
		t.Fatal(err)
	}
	if !detail.LatestFileAt.Equal(tNewest) {
		t.Errorf("latest_file_at v detailu %v, chci %v", detail.LatestFileAt, tNewest)
	}

	asc, err := e.store.ListMovies(ctx, storage.MovieFilter{Sort: "added", Dir: "asc"})
	if err != nil {
		t.Fatal(err)
	}
	if len(asc) != 2 || asc[0].Title != "Amadeus" || asc[1].Title != "Pelíšky" {
		t.Fatalf("filmy vzestupně %+v", asc)
	}

	home, err := e.lib.Home(ctx, e.userID)
	if err != nil {
		t.Fatal(err)
	}
	var row *HomeLibrary
	for i := range home.Libraries {
		if len(home.Libraries[i].Movies) > 0 {
			row = &home.Libraries[i]
		}
	}
	if row == nil || len(row.Movies) != 2 || row.Movies[0].Title != "Pelíšky" || row.Movies[1].Title != "Amadeus" {
		t.Fatalf("home filmy %+v", row)
	}
}

func TestContinueAndUpNext(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e1 := e.episode(t, "Docent", 1, 1)
	e2 := e.episode(t, "Docent", 1, 2)
	e3 := e.episode(t, "Docent", 2, 1)
	movieID, _ := e.movie(t, "Altamira")

	if err := e.lib.MarkWatched(ctx, e.userID, "episode", e1, true); err != nil {
		t.Fatal(err)
	}
	at := time.Now().Add(time.Second)
	if err := e.lib.SaveProgress(ctx, e.userID, ProgressRequest{MovieID: &movieID, PositionSec: 300, DurationSec: 6000, RecordedAt: &at}); err != nil {
		t.Fatal(err)
	}

	items, err := e.lib.Continue(ctx, e.userID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Kind != "movie" || items[1].Episode.ID != e2 || !items[1].Next {
		t.Fatalf("continue %+v", items)
	}

	shows, _ := e.store.ListShows(ctx, storage.ShowFilter{})
	d, err := e.lib.Show(ctx, e.userID, shows[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.UpNext == nil || d.UpNext.ID != e2 || len(d.Seasons) != 2 || d.Seasons[0].WatchedCount != 1 {
		t.Fatalf("show detail %+v", d)
	}
	season, err := e.lib.Season(ctx, e.userID, shows[0].ID, d.Seasons[0].Number)
	if err != nil {
		t.Fatal(err)
	}
	if len(season.Episodes) != d.Seasons[0].EpisodeCount || season.Episodes[0].Progress == nil {
		t.Fatalf("řada %+v", season)
	}
	if _, err := e.lib.Season(ctx, e.userID, shows[0].ID, 99); !errors.Is(err, storage.ErrNotFound) {
		t.Errorf("neexistující řada: %v", err)
	}

	// Poslední díl dokoukaný → seriál z „pokračovat“ zmizí.
	for _, id := range []uuid.UUID{e2, e3} {
		time.Sleep(10 * time.Millisecond)
		if err := e.lib.MarkWatched(ctx, e.userID, "episode", id, true); err != nil {
			t.Fatal(err)
		}
	}
	items, _ = e.lib.Continue(ctx, e.userID, 10)
	if len(items) != 1 || items[0].Kind != "movie" {
		t.Fatalf("po dokoukání %+v", items)
	}
}

func TestPickResult(t *testing.T) {
	res := []plugin.SearchResult{
		{ID: "1", Title: "Pelíšky", OriginalTitle: "Pelíšky", Year: 1999},
		{ID: "2", Title: "Pelíšky 2", Year: 2010},
	}
	if id, ok := pickResult(res, "Pelisky", "", 1999, true); !ok || id != "1" {
		t.Errorf("rok + název bez diakritiky: %s %v", id, ok)
	}
	if id, ok := pickResult(res, "Pelíšky", "", 2000, true); !ok || id != "1" {
		t.Errorf("rok ±1: %s %v", id, ok)
	}
	if id, ok := pickResult(res, "Pelíšky", "", 0, true); !ok || id != "1" {
		t.Errorf("bez roku: jediný výsledek se shodným názvem: %s %v", id, ok)
	}
	twins := append(res, plugin.SearchResult{ID: "3", Title: "Pelíšky", Year: 2021})
	if _, ok := pickResult(twins, "Pelíšky", "", 0, true); ok {
		t.Error("bez roku a dva stejně pojmenované tituly se nesmí párovat automaticky")
	}
	if _, ok := pickResult(res, "Úplně jiný", "", 1980, true); ok {
		t.Error("jiný rok i název")
	}
	if id, ok := pickResult(res[:1], "Pelíšky", "", 0, true); !ok || id != "1" {
		t.Error("jediný výsledek se shodným názvem")
	}
}

func TestPickResultHeuristics(t *testing.T) {
	pretty := []plugin.SearchResult{
		{ID: "1", Title: "Pretty Woman", Year: 1990, Votes: 9233},
		{ID: "2", Title: "Pretty Woman", Year: 1991, Votes: 18},
	}
	if id, ok := pickResult(pretty, "Pretty Woman", "", 0, true); !ok || id != "1" {
		t.Errorf("výrazně nejznámější ze stejně pojmenovaných: %s %v", id, ok)
	}
	pretty[1].Votes = 2000
	if _, ok := pickResult(pretty, "Pretty Woman", "", 0, true); ok {
		t.Error("dva podobně známé stejně pojmenované tituly – rozhodne člověk")
	}

	badBoys := []plugin.SearchResult{
		{ID: "1", Title: "Mizerové", OriginalTitle: "Bad Boys", Year: 1995},
		{ID: "2", Title: "Mizerové: Na život a na smrt", OriginalTitle: "Bad Boys: Ride or Die", Year: 2024},
	}
	if id, ok := pickResult(badBoys, "Mizerové", "Na život a na smrt", 0, true); !ok || id != "2" {
		t.Errorf("název s podtitulem: %s %v", id, ok)
	}
	jumanji := []plugin.SearchResult{{ID: "1", Title: "Jumanji", OriginalTitle: "Jumanji", Year: 1995}}
	if _, ok := pickResult(jumanji, "Jumanji", "Další level", 0, true); ok {
		t.Error("shoda bez podtitulu a bez roku se nesmí párovat")
	}
	hunger := []plugin.SearchResult{{ID: "1", Title: "Hunger Games", Year: 2012}}
	if _, ok := pickResult(hunger, "Hunger Games", "Vražedná pomsta", 2013, true); ok {
		t.Error("shoda bez podtitulu jen s rokem ±1 se nesmí párovat")
	}
	wings := []plugin.SearchResult{{ID: "1", Title: "Křídla vášně", OriginalTitle: "The Wings of the Dove", Year: 1997}}
	if id, ok := pickResult(wings, "Křídla vášně", "The Wings of the Dove", 1998, true); !ok || id != "1" {
		t.Errorf("český a původní název: %s %v", id, ok)
	}

	plusOne := []plugin.SearchResult{{ID: "1", Title: "+1", OriginalTitle: "+1", Year: 2013}}
	if _, ok := pickResult(plusOne, "1", "", 0, true); ok {
		t.Error("číselný název bez roku se nesmí párovat")
	}

	police := []plugin.SearchResult{{ID: "1", Title: "Policejní akademie 4: Občanská patrola", Year: 1987}}
	if id, ok := pickResult(police, "Policejni Akademie 4", "", 0, true); !ok || id != "1" {
		t.Errorf("jediný výsledek začínající názvem: %s %v", id, ok)
	}
	if _, ok := pickResult(police, "Policejni", "", 0, true); ok {
		t.Error("prefix z jednoho slova se nesmí párovat")
	}
	fast := []plugin.SearchResult{{ID: "1", Title: "Rychle a zběsile 10", Year: 2023}}
	if _, ok := pickResult(fast, "Rychle a zběsile 1", "", 0, true); ok {
		t.Error("prefix pokračující číslicí je jiný díl série")
	}

	// Hledání omezené rokem vrací první výsledek s tím rokem vždy.
	riddick := []plugin.SearchResult{{ID: "1", Title: "Into Pitch Black", Year: 2000}}
	if _, ok := pickResult(riddick, "Riddick", "", 2000, false); ok {
		t.Error("první výsledek hledání omezeného rokem se nesmí brát jen kvůli roku")
	}
	if id, ok := pickResult(riddick, "Riddick", "", 2000, true); !ok || id != "1" {
		t.Errorf("první výsledek neomezeného hledání s přesným rokem: %s %v", id, ok)
	}
}

func TestShowIssues(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	file := func(show string, season, number int, name string) {
		t.Helper()
		id, err := e.store.EnsureEpisode(ctx, storage.EpisodeKey{LibraryID: e.showLib, ShowKey: "Seriály/" + show, ShowTitle: show, Season: season, Episode: number})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.store.SaveMedia(ctx, storage.SaveMediaInput{FilePath: "Seriály/" + show + "/" + name, EpisodeID: &id, SizeBytes: 1, ModTime: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	file("Desáté království", 1, 1, "Desáté království 1.avi")
	file("Desáté království", 1, 1, "Desate-Kralovstvi-bez-cisla.avi")
	file("Desáté království", 1, 2, "Desáté království 2.avi")
	file("Desáté království", 1, 4, "Desáté království 4.avi")
	file("V pořádku", 1, 1, "V pořádku S01E01.mkv")
	file("V pořádku", 1, 2, "V pořádku S01E02.mkv")

	got, err := e.lib.ShowIssues(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Title != "Desáté království" {
		t.Fatalf("seriály s nálezy = %+v", got)
	}
	kinds := map[string]ShowIssueItem{}
	for _, it := range got[0].Issues {
		kinds[it.Kind] = it
	}
	if d := kinds[IssueDuplicateFiles]; d.Episode != 1 || len(d.Files) != 2 || len(d.FileSizes) != 2 || d.FileSizes[0] != 1 {
		t.Errorf("duplicita = %+v", d)
	}
	if g := kinds[IssueGap]; len(g.Missing) != 1 || g.Missing[0] != 3 {
		t.Errorf("díra = %+v", g)
	}
	if p := kinds[IssuePositional]; len(p.Files) != 1 || p.Files[0] != "Seriály/Desáté království/Desate-Kralovstvi-bez-cisla.avi" {
		t.Errorf("pořadí = %+v", p)
	}
}

func TestMovieIssues(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	file := func(movieID uuid.UUID, path string) {
		t.Helper()
		if _, err := e.store.SaveMedia(ctx, storage.SaveMediaInput{FilePath: path, MovieID: &movieID, SizeBytes: 1, ModTime: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	// Film ve dvou částech: oba soubory vedou na stejný klíč, nehlásí se.
	pelisky, err := e.store.EnsureMovie(ctx, storage.MovieKey{LibraryID: e.movieLib, SourceKey: "Filmy/pelisky", Title: "Pelíšky"})
	if err != nil {
		t.Fatal(err)
	}
	file(pelisky, "Filmy/pelisky.cd1.avi")
	file(pelisky, "Filmy/pelisky.cd2.avi")
	// Film s přisloučeným cizím souborem.
	red, _ := e.movie(t, "RED")
	file(red, "Filmy/Dej si pohov/Dej si pohov.mkv")
	// Film s jedním souborem.
	e.movie(t, "Amadeus")

	got, err := e.lib.MovieIssues(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != red || len(got[0].Files) != 2 {
		t.Fatalf("filmy s nálezy = %+v", got)
	}
	for _, f := range got[0].Files {
		if f.Detachable != (f.FilePath == "Filmy/Dej si pohov/Dej si pohov.mkv") || f.SizeBytes != 1 {
			t.Errorf("soubor %+v", f)
		}
	}
}

func TestShowFolders(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	var showID uuid.UUID
	file := func(season, number int, name string) {
		t.Helper()
		id, err := e.store.EnsureEpisode(ctx, storage.EpisodeKey{LibraryID: e.showLib, ShowKey: "Seriály/Show", ShowTitle: "Show", Season: season, Episode: number})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.store.SaveMedia(ctx, storage.SaveMediaInput{FilePath: "Seriály/Show/" + name, EpisodeID: &id, SizeBytes: 1, ModTime: time.Now()}); err != nil {
			t.Fatal(err)
		}
		ep, _ := e.store.GetEpisode(ctx, id)
		showID = ep.ShowID
	}
	file(2, 1, "S02/Show S02E01.mkv")
	file(2, 2, "S02/b.mkv")
	file(1, 1, "a.mkv")
	file(1, 2, "c.mkv")

	got, err := e.lib.ShowFolders(ctx, showID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Dir != "Seriály/Show" || got[1].Dir != "Seriály/Show/S02" {
		t.Fatalf("složky = %+v", got)
	}
	if got[0].Season != 1 || got[1].Season != 2 {
		t.Errorf("řady složek %d, %d", got[0].Season, got[1].Season)
	}
	if f := got[1].Files; len(f) != 2 || !f[0].FromName || f[1].FromName || f[1].Name != "b.mkv" || f[1].Episode != 2 {
		t.Errorf("soubory S02 = %+v", f)
	}
}

// TestUpNext ověřuje výběr dílu „na řadě“ nad ručně sestaveným seriálem.
func TestUpNext(t *testing.T) {
	ids := make([]uuid.UUID, 5)
	eps := make([]EpisodeWithProgress, 5)
	for i := range eps {
		ids[i] = uuid.New()
		eps[i] = EpisodeWithProgress{Episode: model.Episode{ID: ids[i], Season: 1, Number: i + 1}}
	}
	done := func(i int) *model.WatchProgress { return &model.WatchProgress{EpisodeID: &ids[i], Completed: true} }
	partial := func(i int) *model.WatchProgress { return &model.WatchProgress{EpisodeID: &ids[i], PositionSec: 120} }
	with := func(progress map[int]*model.WatchProgress) []EpisodeWithProgress {
		out := append([]EpisodeWithProgress(nil), eps...)
		for i, p := range progress {
			out[i].Progress = p
		}
		return out
	}

	cases := []struct {
		name     string
		episodes []EpisodeWithProgress
		latest   *model.WatchProgress
		want     int // index, -1 = nil
	}{
		{"prázdný seriál", nil, nil, -1},
		{"bez rozkoukanosti", with(nil), nil, 0},
		{"za posledním zhlédnutým", with(map[int]*model.WatchProgress{0: done(0), 1: done(1)}), done(1), 2},
		{"naposledy označený dřívější díl", with(map[int]*model.WatchProgress{0: done(0), 1: done(1), 3: done(3)}), done(0), 4},
		{"mezera se přeskočí", with(map[int]*model.WatchProgress{0: done(0), 2: done(2)}), done(2), 3},
		{"rozkoukaný má přednost", with(map[int]*model.WatchProgress{0: done(0), 1: done(1), 2: partial(2)}), partial(2), 2},
		{"rozkoukaný dřívější díl má přednost", with(map[int]*model.WatchProgress{0: partial(0), 3: done(3)}), partial(0), 0},
		{"dokoukaný seriál", with(map[int]*model.WatchProgress{0: done(0), 1: done(1), 2: done(2), 3: done(3), 4: done(4)}), done(4), -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := upNext(c.episodes, c.latest)
			switch {
			case c.want < 0 && got != nil:
				t.Fatalf("čekal nil, dostal díl %d", got.Number)
			case c.want >= 0 && got == nil:
				t.Fatalf("čekal díl %d, dostal nil", c.want+1)
			case c.want >= 0 && got.ID != ids[c.want]:
				t.Fatalf("čekal díl %d, dostal %d", c.want+1, got.Number)
			}
		})
	}
}

// TestUpNextIgnoresMarkOrder: díl na řadě se řídí pořadím v seriálu, ne tím,
// který díl uživatel označil naposledy – a „pokračovat“ ukazuje tentýž díl.
func TestUpNextIgnoresMarkOrder(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e1 := e.episode(t, "Docent", 1, 1)
	e2 := e.episode(t, "Docent", 1, 2)
	e3 := e.episode(t, "Docent", 1, 3)
	e4 := e.episode(t, "Docent", 2, 1)
	e5 := e.episode(t, "Docent", 2, 2)

	// Označeno v pořadí S02E01, S01E02, S01E01 – naposledy změněný je S01E01.
	for _, id := range []uuid.UUID{e4, e2, e1} {
		time.Sleep(10 * time.Millisecond)
		if err := e.lib.MarkWatched(ctx, e.userID, "episode", id, true); err != nil {
			t.Fatal(err)
		}
	}
	shows, _ := e.store.ListShows(ctx, storage.ShowFilter{})
	d, err := e.lib.Show(ctx, e.userID, shows[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.UpNext == nil || d.UpNext.ID != e5 {
		t.Fatalf("čekal S02E02, up_next %+v", d.UpNext)
	}
	items, err := e.lib.Continue(ctx, e.userID, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Episode.ID != e5 || !items[0].Next {
		t.Fatalf("pokračovat %+v", items)
	}

	// Rozkoukaný S01E03 má přednost před dílem za posledním zhlédnutým.
	at := time.Now().Add(time.Second)
	if err := e.lib.SaveProgress(ctx, e.userID, ProgressRequest{EpisodeID: &e3, PositionSec: 300, DurationSec: 1800, RecordedAt: &at}); err != nil {
		t.Fatal(err)
	}
	d, err = e.lib.Show(ctx, e.userID, shows[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.UpNext == nil || d.UpNext.ID != e3 {
		t.Fatalf("čekal rozkoukaný S01E03, up_next %+v", d.UpNext)
	}
	items, _ = e.lib.Continue(ctx, e.userID, 10)
	if len(items) != 1 || items[0].Episode.ID != e3 || items[0].Next {
		t.Fatalf("pokračovat s rozkoukaným %+v", items)
	}
}
