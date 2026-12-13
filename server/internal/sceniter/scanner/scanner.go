// Package scanner sleduje VIDEO_ROOT a udržuje knihovnu filmů a seriálů.
//
// Prochází jen podsložky VIDEO_ROOT, ze kterých admin udělal knihovnu
// (sc_libraries). Typ obsahu určuje knihovna:
//   - v knihovně filmů je soubor ležící naplocho film sám, soubor
//     v podadresáři patří filmu toho adresáře;
//   - v knihovně seriálů je první podadresář seriál, další úroveň může být
//     řada ("S01", "Season 1", "2. řada"); díl ležící naplocho patří seriálu
//     podle textu před číslem dílu ("Show.S01E02").
//
// Soubory mimo knihovny se ignorují.
//
// ffprobe běží mimo databázovou transakci; zápis souboru je pak krátký.
package scanner

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/google/uuid"

	"mediater/internal/core/fsroot"
	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/storage"
)

const (
	stabilizeEvery = 3 * time.Second  // jak často kontrolovat velikost souboru
	stabilizeFor   = 10 * time.Second // jak dlouho musí být velikost beze změny
	ingestTimeout  = 6 * time.Hour    // filmy jsou velké a síť bývá pomalá
)

// ErrScanRunning znamená, že průchod knihovnou už běží.
var ErrScanRunning = errors.New("kontrola knihovny už běží")

// ErrRootMissing znamená, že VIDEO_ROOT neexistuje (nepřipojený disk).
// Scanner v tu chvíli nic nemaže – prázdný adresář by jinak smazal knihovnu.
var ErrRootMissing = errors.New("VIDEO_ROOT neexistuje")

// Status je snímek práce scanneru pro administraci.
type Status struct {
	Running       bool       `json:"running"`
	Trigger       string     `json:"trigger"`
	StartedAt     *time.Time `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
	Processed     int        `json:"processed"`
	Added         int        `json:"added"`
	Removed       int        `json:"removed"`
	Errors        int        `json:"errors"`
	LastError     string     `json:"last_error"`
	WatcherActive bool       `json:"watcher_active"`
	FFprobe       bool       `json:"ffprobe"`
	// Reprobe: znovuprozkoumání souborů se staršími údaji z ffprobe.
	Reprobe ReprobeStatus `json:"reprobe"`
}

// Scanner udržuje knihovnu v souladu s diskem.
type Scanner struct {
	root    string
	store   *storage.Store
	ffprobe string
	log     *slog.Logger

	// OnChange se zavolá po průchodu knihovnou nebo po přidání souboru
	// (spouští párování metadat). Nastavuje se před Start.
	OnChange func()

	appCtx  context.Context
	ingest  sync.Mutex // serializuje zakládání titulů (EnsureMovie není atomické)
	mu      sync.Mutex
	pending map[string]struct{}

	statusMu sync.Mutex
	status   Status
	// queued: průchod vyžádaný během běžícího průchodu (změna knihoven) –
	// spustí se hned po něm.
	queued bool

	reprobe reprober
}

// New vytvoří scanner. ffprobe se hledá v PATH; bez něj se soubory založí
// bez údajů o stopách a přehrávání se rozhoduje jen podle přípony.
func New(root string, store *storage.Store) *Scanner {
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		slog.Warn("ffprobe nenalezen – videa se založí bez údajů o stopách")
		ffprobe = ""
	}
	s := &Scanner{
		root:    root,
		store:   store,
		ffprobe: ffprobe,
		log:     slog.Default().With("component", "sceniter-scanner"),
		appCtx:  context.Background(),
		pending: map[string]struct{}{},
	}
	s.status.FFprobe = ffprobe != ""
	return s
}

// Start spustí počáteční průchod, sledování změn a případný pravidelný průchod.
func (s *Scanner) Start(ctx context.Context, rescanEvery time.Duration) {
	s.appCtx = ctx
	if s.begin("startup") {
		go s.run(ctx)
	}
	go s.watch(ctx)
	if rescanEvery > 0 {
		go func() {
			t := time.NewTicker(rescanEvery)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					if s.begin("periodic") {
						s.run(ctx)
					}
				}
			}
		}()
	}
}

// Rescan spustí průchod na pozadí; když už běží, vrátí ErrScanRunning.
func (s *Scanner) Rescan() error {
	if !s.begin("manual") {
		return ErrScanRunning
	}
	go s.run(s.appCtx)
	return nil
}

// RescanSoon spustí průchod; když už běží, naplánuje další hned po něm.
// Volá se po změně knihoven, kdy běžící průchod pracuje se starým seznamem.
func (s *Scanner) RescanSoon() {
	if s.begin("libraries") {
		go s.run(s.appCtx)
		return
	}
	s.statusMu.Lock()
	s.queued = true
	s.statusMu.Unlock()
}

// Status vrátí snímek stavu.
func (s *Scanner) Status() Status {
	s.statusMu.Lock()
	st := s.status
	s.statusMu.Unlock()
	st.Reprobe = s.ReprobeStatus()
	return st
}

func (s *Scanner) begin(trigger string) bool {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	if s.status.Running {
		return false
	}
	now := time.Now()
	s.status = Status{Running: true, Trigger: trigger, StartedAt: &now,
		WatcherActive: s.status.WatcherActive, FFprobe: s.status.FFprobe}
	return true
}

func (s *Scanner) end() {
	s.statusMu.Lock()
	now := time.Now()
	s.status.Running = false
	s.status.FinishedAt = &now
	queued := s.queued
	s.queued = false
	s.statusMu.Unlock()
	if s.OnChange != nil {
		s.OnChange()
	}
	if queued && s.appCtx.Err() == nil && s.begin("libraries") {
		go s.run(s.appCtx)
		return
	}
	go s.reprobeAfterScan()
}

func (s *Scanner) count(added bool, err error) {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	s.status.Processed++
	if added {
		s.status.Added++
	}
	if err != nil {
		s.status.Errors++
		s.status.LastError = err.Error()
	}
}

func (s *Scanner) fail(err error) {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	s.status.Errors++
	s.status.LastError = err.Error()
}

// run projde knihovny, založí nové a změněné soubory a smaže zmizelé.
func (s *Scanner) run(ctx context.Context) {
	defer s.end()

	if info, err := os.Stat(s.root); err != nil || !info.IsDir() {
		s.log.Warn("VIDEO_ROOT není dostupný, průchod přeskočen", "root", s.root)
		s.fail(ErrRootMissing)
		return
	}
	libs, err := s.store.ListLibraries(ctx, true)
	if err != nil {
		s.fail(err)
		return
	}

	s.log.Info("spouštím průchod videoknihovnou", "root", s.root, "knihovny", len(libs))
	seen := map[string]bool{}
	// walked jsou knihovny, které se prošly celé – jen v nich se smí mazat
	// zmizelé soubory. Chybějící složka (přejmenovaná, nepřipojená) nesmaže nic.
	walked := map[string]bool{}
	for i := range libs {
		lib := &libs[i]
		root := filepath.Join(s.root, lib.Dir)
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			s.log.Warn("složka knihovny neexistuje", "knihovna", lib.Name, "dir", root)
			s.fail(fmt.Errorf("složka knihovny %s neexistuje", lib.Dir))
			continue
		}
		walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil // nečitelný adresář přeskočit, zbytek projít
			}
			if path != root && Ignored(d.Name()) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if d.IsDir() || !IsVideo(path) {
				return nil
			}
			// Odkaz ven z knihovny nebo FIFO se bere jako neexistující –
			// dřívější záznam pro ně se pak uklidí jako zmizelý soubor.
			if !d.Type().IsRegular() {
				if _, err := fsroot.Stat(s.root, path); err != nil {
					return nil
				}
			}
			seen[s.rel(path)] = true
			added, perr := s.processIn(ctx, lib, path)
			s.count(added, perr)
			return nil
		})
		if walkErr != nil {
			s.log.Warn("průchod knihovnou přerušen", "knihovna", lib.Name, "err", walkErr)
			if ctx.Err() != nil {
				return // neúplný průchod nesmí mazat
			}
			continue
		}
		walked[lib.Dir] = true
	}

	paths, err := s.store.ListMediaPaths(ctx)
	if err != nil {
		s.fail(err)
		return
	}
	removed := 0
	for p, id := range paths {
		top, _, _ := strings.Cut(p, "/")
		if seen[p] || !walked[top] {
			continue
		}
		gone, err := s.removeMissing(ctx, p, id)
		if err != nil {
			s.fail(err)
			continue
		}
		if gone {
			removed++
		}
	}
	s.statusMu.Lock()
	s.status.Removed = removed
	s.statusMu.Unlock()
	s.retitleUnmatched(ctx)
	s.log.Info("průchod videoknihovnou dokončen", "soubory", len(seen), "odebráno", removed)
}

// retitleUnmatched znovu rozebere názvy souborů nespárovaných filmů. Známé
// soubory se při průchodu nezakládají znovu, takže by lepší pravidla rozboru
// (a s nimi úspěšnější párování) dostaly jen nově přidané filmy.
// removeMissing smaže řádek souboru, který průchod nenašel – pod zámkem a jen
// když na disku pořád chybí a řádek má stále tutéž cestu (mezitím ho mohla
// přepsat výměna souboru za převedený).
func (s *Scanner) removeMissing(ctx context.Context, rel string, id uuid.UUID) (bool, error) {
	s.ingest.Lock()
	defer s.ingest.Unlock()
	if _, err := os.Lstat(s.abs(rel)); err == nil {
		return false, nil
	}
	rec, err := s.store.MediaByPath(ctx, rel)
	if err != nil || rec.ID != id {
		return false, nil
	}
	return true, s.store.DeleteMedia(ctx, id)
}

func (s *Scanner) retitleUnmatched(ctx context.Context) {
	movies, err := s.store.UnmatchedMovieKeys(ctx)
	if err != nil {
		s.fail(err)
		return
	}
	n := 0
	for _, m := range movies {
		info := ParseMovie(path.Base(m.SourceKey))
		if info.Title == m.Title && info.OriginalTitle == m.OriginalTitle && info.Year == m.Year {
			continue
		}
		if err := s.store.RetitleUnmatchedMovie(ctx, m.ID, info.Title, info.OriginalTitle, info.Year); err != nil {
			s.fail(err)
			continue
		}
		n++
	}
	if n > 0 {
		s.log.Info("názvy nespárovaných filmů přepočítány", "filmů", n)
	}
}

func (s *Scanner) rel(abs string) string {
	r, err := filepath.Rel(s.root, abs)
	if err != nil {
		return abs
	}
	return filepath.ToSlash(r)
}

// libraryFor najde zapnutou knihovnu, do které soubor patří (podle první
// složky cesty), nebo nil.
func (s *Scanner) libraryFor(ctx context.Context, rel string) (*model.Library, error) {
	top, _, ok := strings.Cut(rel, "/")
	if !ok {
		return nil, nil // soubor přímo ve VIDEO_ROOT nepatří žádné knihovně
	}
	libs, err := s.store.ListLibraries(ctx, true)
	if err != nil {
		return nil, err
	}
	for i := range libs {
		if libs[i].Dir == top {
			return &libs[i], nil
		}
	}
	return nil, nil
}

// process založí nebo aktualizuje jeden soubor (sledování změn). Soubor
// mimo knihovny se ignoruje.
func (s *Scanner) process(ctx context.Context, abs string) (bool, error) {
	lib, err := s.libraryFor(ctx, s.rel(abs))
	if err != nil || lib == nil {
		return false, err
	}
	return s.processIn(ctx, lib, abs)
}

// processIn založí nebo aktualizuje jeden soubor knihovny. Vrací true
// u nového souboru.
func (s *Scanner) processIn(ctx context.Context, lib *model.Library, abs string) (bool, error) {
	return s.processFile(ctx, lib, abs, false)
}

// processFile je processIn; reprobe = znovu prozkoumat i nezměněný soubor.
func (s *Scanner) processFile(ctx context.Context, lib *model.Library, abs string, reprobe bool) (bool, error) {
	// Jen běžný soubor nebo odkaz na něj uvnitř VIDEO_ROOT – odkaz ven by
	// zpřístupnil cizí soubor, FIFO by zablokovalo ffprobe.
	info, err := fsroot.Stat(s.root, abs)
	if err != nil {
		return false, nil
	}
	rel := s.rel(abs)

	existing, err := s.store.MediaByPath(ctx, rel)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return false, err
	}
	changed := reprobe || existing == nil || !existing.Probed || existing.SizeBytes != info.Size() ||
		!existing.ModTime.Equal(info.ModTime().UTC().Truncate(time.Second))

	in := storage.SaveMediaInput{
		FilePath:  rel,
		SizeBytes: info.Size(),
		ModTime:   info.ModTime().UTC().Truncate(time.Second),
		Subtitles: s.subtitlesFor(abs),
	}
	if changed && s.ffprobe != "" {
		in.Probe = Probe(ctx, s.ffprobe, abs)
	}
	embedded := s.embeddedTitle(ctx, lib, abs, rel, existing, &in)

	s.ingest.Lock()
	defer s.ingest.Unlock()
	// Mezitím mohla soubor přesunout nebo nahradit výměna (ReplaceFile) –
	// pak by se pod starou cestou založil řádek bez souboru, nebo zapsaly
	// údaje staré verze. Nový stav zpracuje událost sledování či další průchod.
	if fi, err := os.Stat(abs); err != nil || fi.Size() != in.SizeBytes ||
		!fi.ModTime().UTC().Truncate(time.Second).Equal(in.ModTime) {
		return false, nil
	}

	// Nový soubor se zařadí podle cesty. Známý soubor zůstává u svého filmu
	// nebo dílu; jen díl, jehož číslo je v názvu souboru, se opraví, když
	// soubor patří jinam (číslování podle pořadí při postupném kopírování),
	// a film s klíčem podle staršího pravidla (podsložka = film) se přeřadí.
	if existing != nil {
		in.MovieID, in.EpisodeID = existing.MovieID, existing.EpisodeID
		if lib.Kind == model.KindShow && in.EpisodeID != nil {
			if err := s.reassignEpisode(ctx, lib, abs, rel, embedded, &in); err != nil {
				return false, err
			}
		}
		if lib.Kind == model.KindMovie && in.MovieID != nil {
			if err := s.reassignMovie(ctx, lib, rel, &in); err != nil {
				return false, err
			}
		}
	} else if err := s.classify(ctx, lib, abs, rel, embedded, &in); err != nil {
		return false, err
	}
	if _, err := s.store.SaveMedia(ctx, in); err != nil {
		return false, err
	}
	return existing == nil, nil
}

// classify určí film nebo díl, ke kterému soubor patří, a případně ho
// založí. Typ určuje knihovna; parts[0] je její složka.
func (s *Scanner) classify(ctx context.Context, lib *model.Library, abs, rel, embedded string, in *storage.SaveMediaInput) error {
	parts := strings.Split(rel, "/")
	stem := strings.TrimSuffix(parts[len(parts)-1], filepath.Ext(rel))

	if lib.Kind == model.KindShow {
		return s.asEpisode(ctx, lib, abs, parts[1:], parts[:1], stem, embedded, in)
	}
	return s.asMovie(ctx, lib, parts[1:], parts[:1], stem, in)
}

// asMovie: parts je cesta pod adresářem filmů (prefix), poslední je soubor.
func (s *Scanner) asMovie(ctx context.Context, lib *model.Library, parts, prefix []string, stem string, in *storage.SaveMediaInput) error {
	key, info := movieKey(prefix, parts, stem)
	id, err := s.store.EnsureMovie(ctx, storage.MovieKey{
		LibraryID: lib.ID, SourceKey: key, Title: info.Title, OriginalTitle: info.OriginalTitle, Year: info.Year,
	})
	if err != nil {
		return err
	}
	in.MovieID = &id
	return nil
}

// movieKey určí klíč a údaje filmu. Ve filmech je film vždy soubor –
// podsložky jen třídí ("Divadelní hry", "Detektivky…") a do názvu ani roku
// nevstupují. Díly jednoho filmu (cd1, cd2) ve stejné složce sdílejí klíč.
func movieKey(prefix, parts []string, stem string) (string, MovieInfo) {
	base, _ := StripPart(stem)
	path := append(append(append([]string{}, prefix...), parts[:len(parts)-1]...), base)
	return strings.Join(path, "/"), ParseMovie(base)
}

// reassignMovie přeřadí známý soubor filmu, jehož klíč neodpovídá žádnému
// z jeho souborů (film založený dřív podle podsložky). Když všechny soubory
// filmu vedou na stejný nový klíč, film se jen přejmenuje a zůstanou mu
// metadata; jinak soubor dostane vlastní film. Filmy sloučené podle
// metadat (víc verzí) mají klíč jednoho ze souborů a zůstanou, jak jsou.
func (s *Scanner) reassignMovie(ctx context.Context, lib *model.Library, rel string, in *storage.SaveMediaInput) error {
	key, info := movieKeyOf(rel)
	cur, err := s.store.MovieSourceKey(ctx, *in.MovieID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}
	if err != nil || cur == key {
		return err
	}
	paths, err := s.store.MovieFilePaths(ctx, *in.MovieID)
	if err != nil {
		return err
	}
	whole := true
	for _, p := range paths {
		k, _ := movieKeyOf(p)
		if k == cur {
			return nil
		}
		whole = whole && k == key
	}

	mk := storage.MovieKey{LibraryID: lib.ID, SourceKey: key, Title: info.Title, OriginalTitle: info.OriginalTitle, Year: info.Year}
	if whole {
		ok, err := s.store.RekeyMovie(ctx, *in.MovieID, mk)
		if err != nil {
			return err
		}
		if ok {
			s.log.Info("film přejmenován podle souboru", "z", cur, "na", key)
			return nil
		}
	} else {
		// Film sdružoval víc filmů (podsložka) – jeho metadata nepatří
		// jistě žádnému z nich, zbylé soubory se spárují znovu.
		if err := s.store.SetMatchState(ctx, model.KindMovie, *in.MovieID, model.MatchUnmatched); err != nil {
			return err
		}
	}
	id, err := s.store.EnsureMovie(ctx, mk)
	if err != nil {
		return err
	}
	s.log.Info("soubor přeřazen k vlastnímu filmu", "path", rel, "z", cur)
	in.MovieID = &id
	return nil
}

// ErrPrimaryFile znamená, že soubor nelze oddělit od filmu: film nese jeho
// klíč (vznikl z něj), oddělit lze jen soubory, které se k němu přisloučily.
var ErrPrimaryFile = errors.New("soubor drží film, oddělit lze jen ostatní soubory")

// MovieKeyOf vrátí klíč filmu, ke kterému soubor podle cesty patří.
func MovieKeyOf(rel string) string {
	key, _ := movieKeyOf(rel)
	return key
}

// DetachFile oddělí soubor od filmu, se kterým se sloučil podle metadat
// (chybné párování), do filmu podle vlastní cesty. Nový film je nespárovaný
// a automatické párování ho chvíli vynechá, aby ho hned zase nesloučilo –
// editor ho spáruje ručně. Vrací ID filmu, ke kterému soubor teď patří.
func (s *Scanner) DetachFile(ctx context.Context, mediaID uuid.UUID) (uuid.UUID, error) {
	s.ingest.Lock()
	defer s.ingest.Unlock()

	rec, err := s.store.MediaByID(ctx, mediaID)
	if err != nil {
		return uuid.Nil, err
	}
	if rec.MovieID == nil {
		return uuid.Nil, storage.ErrNotFound
	}
	movie, err := s.store.GetMovie(ctx, *rec.MovieID)
	if err != nil {
		return uuid.Nil, err
	}
	key, info := movieKeyOf(rec.FilePath)
	if key == movie.SourceKey {
		return uuid.Nil, ErrPrimaryFile
	}
	id, err := s.store.EnsureMovie(ctx, storage.MovieKey{
		LibraryID: movie.LibraryID, SourceKey: key, Title: info.Title, OriginalTitle: info.OriginalTitle, Year: info.Year,
	})
	if err != nil {
		return uuid.Nil, err
	}
	if err := s.store.MoveMediaToMovie(ctx, mediaID, id); err != nil {
		return uuid.Nil, err
	}
	if err := s.store.MarkMatchAttempt(ctx, model.KindMovie, id); err != nil {
		return uuid.Nil, err
	}
	s.log.Info("soubor oddělen od filmu", "path", rec.FilePath, "z", movie.Title)
	return id, nil
}

// movieKeyOf je movieKey pro relativní cestu souboru (první část je
// složka knihovny).
func movieKeyOf(rel string) (string, MovieInfo) {
	parts := strings.Split(rel, "/")
	return movieKey(parts[:1], parts[1:], strings.TrimSuffix(parts[len(parts)-1], filepath.Ext(rel)))
}

// asEpisode: parts je cesta pod adresářem seriálů, první je adresář seriálu.
func (s *Scanner) asEpisode(ctx context.Context, lib *model.Library, abs string, parts, prefix []string, stem, embedded string, in *storage.SaveMediaInput) error {
	key, _ := episodeKey(lib, abs, parts, prefix, stem, embedded)
	id, err := s.store.EnsureEpisode(ctx, key)
	if err != nil {
		return err
	}
	in.EpisodeID = &id
	return nil
}

// episodeKey určí seriál, řadu a díl souboru. fromName říká, že číslo dílu
// je v názvu souboru (nebo v názvu vloženém v souboru) – jinak je to pořadí
// v adresáři, které se mění.
func episodeKey(lib *model.Library, abs string, parts, prefix []string, stem, embedded string) (key storage.EpisodeKey, fromName bool) {
	var showDir string
	if len(parts) >= 2 {
		showDir = parts[0]
	} else {
		// Díl ležící naplocho: seriál je text před číslem dílu ("Show.S01E02").
		loc := sxxexxRe.FindStringIndex(stem)
		if loc == nil {
			loc = nxnnRe.FindStringIndex(stem)
		}
		showDir = stem
		if loc != nil && loc[0] > 0 {
			showDir = stem[:loc[0]]
		}
	}
	show := ParseMovie(showDir)
	if show.Year == 0 {
		// Rok seriálu často nese jen název dílu ("Seriál.e01.1999.PDTV").
		show.Year = ParseMovie(stem).Year
	}
	showKey := strings.Join(append(append([]string{}, prefix...), showDir), "/")
	if len(parts) < 2 {
		showKey = strings.Join(append(append([]string{}, prefix...), "@"+show.Title), "/")
	}
	dirSeason := seasonOfDirs(parts, show.Title)
	ep := fileEpisode(len(parts) >= 2, stem, show.Title, max(dirSeason, 1), embedded)

	season := ep.Season
	if season == 0 {
		season = max(dirSeason, 1)
	}
	number := ep.Episode
	switch {
	case !ep.OK:
		number = positionInDir(abs, show.Title, max(dirSeason, 1))
	case ep.Loose && ep.Season == 0 && dirSeason > 1:
		number -= absoluteOffset(abs, show.Title, dirSeason)
	}

	return storage.EpisodeKey{
		LibraryID: lib.ID, ShowKey: showKey, ShowTitle: show.Title, ShowYear: show.Year,
		Season: season, Episode: number, Title: ep.Title,
	}, ep.OK
}

// seasonOfDirs vrátí číslo řady podle podsložek seriálu (parts[0] je složka
// seriálu, poslední soubor), 0 = žádná složka řady.
func seasonOfDirs(parts []string, show string) int {
	season := 0
	for _, dir := range parts[1:max(len(parts)-1, 1)] {
		if n, ok := ParseSeasonDirIn(dir, show); ok {
			season = n
		}
	}
	return season
}

// absoluteOffset pozná složku řady s díly číslovanými přes celý seriál
// ("S05/Colombo 32…" až "Colombo 37…") a vrátí, o kolik čísla posunout, aby
// řada začínala dílem 1 – tak čísluje díly zdroj metadat. Počítá jen soubory
// s volným číslem ("S03E07" vedle nich nevadí); posouvá, když jsou aspoň dva
// a nejmenší číslo je větší než jejich počet (u neúplné řady číslované od 1
// to nenastane).
func absoluteOffset(abs, show string, season int) int {
	entries, err := os.ReadDir(filepath.Dir(abs))
	if err != nil {
		return 0
	}
	files, lowest := 0, 0
	for _, e := range entries {
		if e.IsDir() || !IsVideo(e.Name()) || Ignored(e.Name()) {
			continue
		}
		ep := ParseEpisodeIn(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())), show, season)
		if !ep.OK || !ep.Loose || ep.Season != 0 {
			continue
		}
		files++
		if lowest == 0 || ep.Episode < lowest {
			lowest = ep.Episode
		}
	}
	if files < 2 || lowest <= files {
		return 0
	}
	return lowest - 1
}

// fileEpisode přečte číslo dílu z názvu souboru (ve složce seriálu bez
// názvu seriálu na začátku), případně z názvu vloženého v souboru.
func fileEpisode(inShowDir bool, stem, show string, season int, embedded string) EpisodeInfo {
	var ep EpisodeInfo
	if inShowDir {
		ep = ParseEpisodeIn(stem, show, season)
	} else {
		ep = ParseEpisode(stem)
	}
	if !ep.OK && embedded != "" {
		ep = ParseEmbeddedTitle(embedded)
	}
	return ep
}

// EpisodeFromPath přečte číslo dílu souboru s cestou rel (relativní k
// VIDEO_ROOT, první složka je knihovna) stejně jako průchod knihovnou.
// OK = false znamená, že díl je očíslovaný podle pořadí v adresáři.
func EpisodeFromPath(rel, embedded string) EpisodeInfo {
	parts := strings.Split(rel, "/")
	if len(parts) > 0 {
		parts = parts[1:]
	}
	if len(parts) == 0 {
		return EpisodeInfo{}
	}
	file := parts[len(parts)-1]
	stem := strings.TrimSuffix(file, path.Ext(file))
	if len(parts) >= 2 {
		show := ParseMovie(parts[0]).Title
		return fileEpisode(true, stem, show, max(seasonOfDirs(parts, show), 1), embedded)
	}
	return fileEpisode(false, stem, "", 0, embedded)
}

// embeddedTitle vrátí název vložený v souboru. U známého souboru seriálu,
// jehož název číslo dílu nenese a název vložený v souboru se ještě nezjišťoval,
// ho dočte (rychlý ffprobe jen tagů) a uloží přes in.EmbeddedTitle.
func (s *Scanner) embeddedTitle(ctx context.Context, lib *model.Library, abs, rel string, existing *storage.MediaRecord, in *storage.SaveMediaInput) string {
	if in.Probe != nil {
		return in.Probe.Title
	}
	if existing == nil || lib.Kind != model.KindShow {
		return ""
	}
	if existing.EmbeddedTitle != nil {
		return *existing.EmbeddedTitle
	}
	if s.ffprobe == "" || EpisodeFromPath(rel, "").OK {
		return ""
	}
	title, err := ProbeTitle(ctx, s.ffprobe, abs)
	if err != nil {
		return ""
	}
	in.EmbeddedTitle = &title
	return title
}

// reassignEpisode přeřadí známý soubor k jinému dílu, když název souboru
// jednoznačně určuje jiný díl, než ke kterému patří. Opravuje díly očíslované
// podle pořadí v adresáři ve chvíli, kdy ještě nebyly zkopírované všechny.
func (s *Scanner) reassignEpisode(ctx context.Context, lib *model.Library, abs, rel, embedded string, in *storage.SaveMediaInput) error {
	parts := strings.Split(rel, "/")
	stem := strings.TrimSuffix(parts[len(parts)-1], filepath.Ext(rel))
	key, fromName := episodeKey(lib, abs, parts[1:], parts[:1], stem, embedded)
	if !fromName {
		return nil
	}
	cur, err := s.store.GetEpisode(ctx, *in.EpisodeID)
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if cur.Season == key.Season && cur.Number == key.Episode {
		return nil
	}
	id, err := s.store.EnsureEpisode(ctx, key)
	if err != nil {
		return err
	}
	s.log.Info("soubor přeřazen k jinému dílu", "path", rel,
		"z", fmt.Sprintf("S%02dE%02d", cur.Season, cur.Number), "na", fmt.Sprintf("S%02dE%02d", key.Season, key.Episode))
	in.EpisodeID = &id
	return nil
}

// positionInDir vrátí číslo dílu pro soubor bez čísla v názvu: jeho pořadí
// mezi takovými videi v adresáři (1 = první), přičemž čísla, která sousední
// soubory nesou v názvu, se přeskočí – soubor bez čísla se tak nesloučí
// s dílem, který už ve složce je.
func positionInDir(abs, show string, season int) int {
	entries, err := os.ReadDir(filepath.Dir(abs))
	if err != nil {
		return 1
	}
	taken := map[int]bool{}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !IsVideo(e.Name()) || Ignored(e.Name()) {
			continue
		}
		if ep := ParseEpisodeIn(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())), show, season); ep.OK {
			taken[ep.Episode] = true
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	pos := 0
	for _, n := range names {
		pos++
		for taken[pos] {
			pos++
		}
		if n == filepath.Base(abs) {
			return pos
		}
	}
	return 1
}

// subtitlesFor najde externí titulky vedle videa.
func (s *Scanner) subtitlesFor(abs string) []storage.SubtitleFile {
	dir := filepath.Dir(abs)
	stem := strings.TrimSuffix(filepath.Base(abs), filepath.Ext(abs))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []storage.SubtitleFile
	for _, e := range entries {
		if e.IsDir() || Ignored(e.Name()) {
			continue
		}
		lang, forced, ok := SubtitleMatch(stem, e.Name())
		if !ok {
			continue
		}
		// Titulky čte přehrávač každého čtenáře: odkaz mimo knihovnu ani
		// jiný než běžný soubor se nezapíše.
		if _, err := fsroot.Stat(s.root, filepath.Join(dir, e.Name())); err != nil {
			continue
		}
		out = append(out, storage.SubtitleFile{
			FilePath: s.rel(filepath.Join(dir, e.Name())),
			Language: lang,
			Format:   SubtitleExts[strings.ToLower(filepath.Ext(e.Name()))],
			Forced:   forced,
		})
	}
	return out
}

// ---- sledování změn ----

func (s *Scanner) setWatcher(active bool) {
	s.statusMu.Lock()
	s.status.WatcherActive = active
	s.statusMu.Unlock()
}

func (s *Scanner) watch(ctx context.Context) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		s.log.Error("nelze spustit sledování videoknihovny", "err", err)
		return
	}
	defer w.Close()

	_ = filepath.WalkDir(s.root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			if path != s.root && Ignored(d.Name()) {
				return filepath.SkipDir
			}
			_ = w.Add(path)
		}
		return nil
	})
	s.setWatcher(true)
	defer s.setWatcher(false)

	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-w.Events:
			if !ok {
				return
			}
			s.handle(ctx, w, ev)
		case err, ok := <-w.Errors:
			if !ok {
				return
			}
			s.log.Warn("sledování videoknihovny", "err", err)
		}
	}
}

func (s *Scanner) handle(ctx context.Context, w *fsnotify.Watcher, ev fsnotify.Event) {
	name := filepath.Base(ev.Name)
	if Ignored(name) {
		return
	}
	if ev.Has(fsnotify.Create) {
		if fi, err := os.Stat(ev.Name); err == nil && fi.IsDir() {
			// Odkaz na složku mimo VIDEO_ROOT se nesleduje.
			if fsroot.Contains(s.root, ev.Name) {
				_ = w.Add(ev.Name)
			}
			return
		}
	}
	switch {
	case (ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename)) && IsVideo(ev.Name):
		s.forget(ctx, ev.Name)
	case (ev.Has(fsnotify.Create) || ev.Has(fsnotify.Write)) && IsVideo(ev.Name):
		if s.markPending(ev.Name) {
			go s.waitAndProcess(ctx, ev.Name)
		}
	case (ev.Has(fsnotify.Create) || ev.Has(fsnotify.Write) || ev.Has(fsnotify.Remove)) &&
		SubtitleExts[strings.ToLower(filepath.Ext(name))] != "":
		s.refreshSubtitles(ctx, ev.Name)
	}
}

// forget odebere z knihovny soubor, který zmizel z disku. Pod zámkem a po
// nové kontrole disku: výměna souboru (ReplaceFile) mezitím mohla soubor
// nahradit, nebo řádek přepsat na novou cestu – ten se mazat nesmí.
func (s *Scanner) forget(ctx context.Context, abs string) {
	s.ingest.Lock()
	defer s.ingest.Unlock()
	if _, err := os.Lstat(abs); err == nil {
		// Soubor na místě je (nahrazený): zpracuje se jako změněný.
		if s.markPending(abs) {
			go s.waitAndProcess(ctx, abs)
		}
		return
	}
	rec, err := s.store.MediaByPath(ctx, s.rel(abs))
	if err != nil {
		return
	}
	if err := s.store.DeleteMedia(ctx, rec.ID); err != nil {
		s.log.Warn("odebrání videa", "path", s.rel(abs), "err", err)
	}
}

// refreshSubtitles znovu spáruje titulky u videí ve stejném adresáři.
func (s *Scanner) refreshSubtitles(ctx context.Context, subPath string) {
	entries, err := os.ReadDir(filepath.Dir(subPath))
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() || !IsVideo(e.Name()) {
			continue
		}
		stem := strings.TrimSuffix(e.Name(), filepath.Ext(e.Name()))
		if _, _, ok := SubtitleMatch(stem, filepath.Base(subPath)); ok {
			abs := filepath.Join(filepath.Dir(subPath), e.Name())
			if _, err := s.store.MediaByPath(ctx, s.rel(abs)); err == nil {
				_, perr := s.process(ctx, abs)
				if perr != nil {
					s.log.Warn("titulky", "path", s.rel(abs), "err", perr)
				}
			}
		}
	}
}

func (s *Scanner) markPending(p string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.pending[p]; ok {
		return false
	}
	s.pending[p] = struct{}{}
	return true
}

func (s *Scanner) clearPending(p string) {
	s.mu.Lock()
	delete(s.pending, p)
	s.mu.Unlock()
}

// waitAndProcess počká, až se velikost souboru přestane měnit (kopírování
// skončilo), a pak ho založí.
func (s *Scanner) waitAndProcess(ctx context.Context, abs string) {
	defer s.clearPending(abs)
	deadline := time.Now().Add(ingestTimeout)
	var last int64 = -1
	var stable time.Duration
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(stabilizeEvery):
		}
		if time.Now().After(deadline) {
			return
		}
		fi, err := os.Stat(abs)
		if err != nil {
			return
		}
		if fi.Size() > 0 && fi.Size() == last {
			stable += stabilizeEvery
			if stable >= stabilizeFor {
				added, err := s.process(ctx, abs)
				s.count(added, err)
				if err != nil {
					s.log.Warn("založení videa", "path", s.rel(abs), "err", err)
				}
				if s.OnChange != nil {
					s.OnChange()
				}
				return
			}
		} else {
			last, stable = fi.Size(), 0
		}
	}
}
