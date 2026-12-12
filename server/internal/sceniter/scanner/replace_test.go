package scanner

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/storage"
)

func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fileExists(root, rel string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

type swapEnv struct {
	t     *testing.T
	root  string
	store *storage.Store
	s     *Scanner
	media uuid.UUID
	job   uuid.UUID
	src   string
	work  string
}

// newSwapEnv založí knihovnu s filmem, externími titulky a výsledkem
// převodu v pracovní složce a úlohu ve stavu ready.
func newSwapEnv(t *testing.T) *swapEnv {
	t.Helper()
	root := t.TempDir()
	e := &swapEnv{t: t, root: root, src: "Filmy/Film (2020)/Film.mkv"}
	writeFile(t, root, e.src, "original video")
	writeFile(t, root, "Filmy/Film (2020)/Film.cs.srt", "1\n00:00:01,000 --> 00:00:02,000\nAhoj\n")
	writeFile(t, root, "Filmy/Film (2020)/Film.en.ass", "[Script Info]\n")
	e.store = newTestStore(t)
	addLibrary(t, e.store, "Filmy", model.KindMovie)
	e.s = New(root, e.store)
	e.s.ffprobe = ""
	scanOnce(t, e.s)
	rec, err := e.store.MediaByPath(context.Background(), e.src)
	if err != nil {
		t.Fatal(err)
	}
	e.media = rec.ID

	info, _ := os.Stat(filepath.Join(root, filepath.FromSlash(e.src)))
	mtime := info.ModTime().Unix()
	job := &storage.OptimizeJob{MediaID: &e.media, Kind: "movie", Title: "Film", SourcePath: e.src,
		SourceSize: info.Size(), SourceMtime: &mtime, Profile: json.RawMessage(`{}`), Plan: json.RawMessage(`{}`)}
	if err := e.store.InsertOptimizeJob(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	e.job = job.ID
	if _, err := e.store.UpdateOptimizeJob(context.Background(), e.job, nil, storage.JobReady, storage.JobUpdate{}); err != nil {
		t.Fatal(err)
	}
	e.work = WorkPath(e.src, e.job)
	writeFile(t, root, e.work+"/out.mp4", "converted video, a bit shorter")
	writeFile(t, root, e.work+"/ass-3.ass", "[Script Info]\nTitle: signs\n")
	return e
}

func (e *swapEnv) request(commitErr error) ReplaceRequest {
	info, _ := os.Stat(filepath.Join(e.root, filepath.FromSlash(e.src)))
	mtime := info.ModTime().Unix()
	ctx := context.Background()
	return ReplaceRequest{
		MediaID: e.media, SourcePath: e.src, SourceSize: info.Size(), SourceMtime: &mtime,
		Output:    filepath.Join(e.root, filepath.FromSlash(e.work), "out.mp4"),
		Extracted: []ExtractedSub{{File: filepath.Join(e.root, filepath.FromSlash(e.work), "ass-3.ass"), Language: "en"}},
		EmbedSubs: []string{"Filmy/Film (2020)/Film.cs.srt"},
		Journal: func(moves []storage.FileMove, target, backup string) error {
			_, err := e.store.UpdateOptimizeJob(ctx, e.job, []string{storage.JobReady}, storage.JobSwapping,
				storage.JobUpdate{Moves: &moves, TargetPath: &target, BackupPath: &backup})
			return err
		},
		Commit: func(in storage.SaveMediaInput, backupSize int64) error {
			if commitErr != nil {
				return commitErr
			}
			return e.store.SwapMedia(ctx, storage.SwapInput{MediaID: e.media, OldPath: e.src, Media: in, JobID: e.job,
				JobFrom: storage.JobSwapping, JobState: storage.JobDone, JobUpdate: storage.JobUpdate{BackupSize: &backupSize}})
		},
	}
}

func TestReplaceFileKeepsMediaID(t *testing.T) {
	e := newSwapEnv(t)
	ctx := context.Background()
	if err := e.s.ReplaceFile(ctx, e.request(nil)); err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"Filmy/Film (2020)/Film.mp4",
		"Filmy/.originals/Film (2020)/Film.mkv",
		"Filmy/.originals/Film (2020)/Film.cs.srt",
		"Filmy/Film (2020)/Film.en.ass",   // původní externí titulky zůstaly
		"Filmy/Film (2020)/Film.en.2.ass", // vyjmuté nepřepsaly existující
	} {
		if !fileExists(e.root, rel) {
			t.Errorf("chybí %s", rel)
		}
	}
	for _, rel := range []string{e.src, "Filmy/Film (2020)/Film.cs.srt"} {
		if fileExists(e.root, rel) {
			t.Errorf("%s měl zmizet", rel)
		}
	}
	mf, err := e.store.GetMedia(ctx, e.media)
	if err != nil {
		t.Fatal(err)
	}
	if mf.FilePath != "Filmy/Film (2020)/Film.mp4" {
		t.Fatalf("řádek souboru: %s", mf.FilePath)
	}
	if len(mf.Subtitles) != 2 {
		t.Fatalf("externí titulky po výměně: %+v", mf.Subtitles)
	}
	job, _ := e.store.GetOptimizeJob(ctx, e.job)
	if job.State != storage.JobDone || job.BackupPath == nil || *job.BackupPath != "Filmy/.originals/Film (2020)/Film.mkv" {
		t.Fatalf("úloha po výměně: %s %v", job.State, job.BackupPath)
	}

	// Další průchod knihovnou nic nesmaže ani nezdvojí.
	scanOnce(t, e.s)
	paths, _ := e.store.ListMediaPaths(ctx)
	if len(paths) != 1 || paths["Filmy/Film (2020)/Film.mp4"] != e.media {
		t.Fatalf("knihovna po průchodu: %v", paths)
	}

	// Obnova vrátí originál na místo pod stejným ID.
	err = e.s.RestoreFile(ctx, RestoreRequest{MediaID: &e.media, Current: "Filmy/Film (2020)/Film.mp4", Moves: job.Moves,
		Journal: func([]storage.FileMove) error { return nil },
		Commit: func(in *storage.SaveMediaInput) error {
			if in == nil {
				return errors.New("chybí stav souboru")
			}
			_, _ = e.store.UpdateOptimizeJob(ctx, e.job, nil, storage.JobRestoring, storage.JobUpdate{})
			return e.store.SwapMedia(ctx, storage.SwapInput{MediaID: e.media, OldPath: "Filmy/Film (2020)/Film.mp4",
				Media: *in, JobID: e.job, JobFrom: storage.JobRestoring, JobState: storage.JobRestored})
		}})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{e.src, "Filmy/Film (2020)/Film.cs.srt", "Filmy/.trash/Film (2020)/Film.mp4",
		"Filmy/.trash/Film (2020)/Film.en.2.ass", "Filmy/Film (2020)/Film.en.ass"} {
		if !fileExists(e.root, rel) {
			t.Errorf("po obnově chybí %s", rel)
		}
	}
	if mf, _ := e.store.GetMedia(ctx, e.media); mf == nil || mf.FilePath != e.src {
		t.Fatalf("řádek po obnově: %+v", mf)
	}
}

func TestReplaceFileRefusesTargetCollision(t *testing.T) {
	e := newSwapEnv(t)
	writeFile(t, e.root, "Filmy/Film (2020)/Film.mp4", "someone else's file")
	err := e.s.ReplaceFile(context.Background(), e.request(nil))
	if !errors.Is(err, ErrTargetExists) {
		t.Fatalf("chci ErrTargetExists, je %v", err)
	}
	if !fileExists(e.root, e.src) || !fileExists(e.root, e.work+"/out.mp4") {
		t.Fatal("při kolizi se nesmí nic přesunout")
	}
}

func TestReplaceFileRefusesChangedSource(t *testing.T) {
	e := newSwapEnv(t)
	req := e.request(nil)
	writeFile(t, e.root, e.src, "original video, re-encoded by hand meanwhile")
	if err := e.s.ReplaceFile(context.Background(), req); !errors.Is(err, ErrSourceChanged) {
		t.Fatalf("chci ErrSourceChanged, je %v", err)
	}
}

func TestReplaceFileUndoesMovesWhenCommitFails(t *testing.T) {
	e := newSwapEnv(t)
	boom := errors.New("disk full")
	if err := e.s.ReplaceFile(context.Background(), e.request(boom)); !errors.Is(err, boom) {
		t.Fatalf("chci chybu zápisu, je %v", err)
	}
	for _, rel := range []string{e.src, "Filmy/Film (2020)/Film.cs.srt", e.work + "/out.mp4", e.work + "/ass-3.ass"} {
		if !fileExists(e.root, rel) {
			t.Errorf("po neúspěšné výměně chybí %s", rel)
		}
	}
	if fileExists(e.root, "Filmy/Film (2020)/Film.mp4") {
		t.Error("výsledek zůstal v knihovně")
	}
	if rec, err := e.store.MediaByPath(context.Background(), e.src); err != nil || rec.ID != e.media {
		t.Fatalf("řádek souboru: %v %v", rec, err)
	}
}

func TestRollBackInterruptedSwap(t *testing.T) {
	e := newSwapEnv(t)
	moves := []storage.FileMove{
		{From: e.src, To: "Filmy/.originals/Film (2020)/Film.mkv", Kind: "original"},
		{From: "Filmy/Film (2020)/Film.cs.srt", To: "Filmy/.originals/Film (2020)/Film.cs.srt", Kind: "subtitle"},
		{From: e.work + "/out.mp4", To: "Filmy/Film (2020)/Film.mp4", Kind: "output"},
	}
	// Pád po prvním přesunu.
	if err := os.MkdirAll(filepath.Join(e.root, "Filmy/.originals/Film (2020)"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(e.root, e.src), filepath.Join(e.root, "Filmy/.originals/Film (2020)/Film.mkv")); err != nil {
		t.Fatal(err)
	}
	if err := e.s.RollBack(moves); err != nil {
		t.Fatal(err)
	}
	if !fileExists(e.root, e.src) || fileExists(e.root, "Filmy/.originals/Film (2020)/Film.mkv") {
		t.Fatal("originál se nevrátil")
	}

	// Obě verze na disku: nejasné, nic se nemění.
	writeFile(t, e.root, "Filmy/.originals/Film (2020)/Film.mkv", "copy")
	if err := e.s.RollBack(moves); !errors.Is(err, ErrUnclear) {
		t.Fatalf("chci ErrUnclear, je %v", err)
	}
}

func TestWatcherKeepsReplacedFile(t *testing.T) {
	e := newSwapEnv(t)
	// Výsledek pod stejným názvem jako zdroj (MP4 → MP4): událost odebrání
	// staré verze nesmí smazat řádek, který výměna přepsala.
	abs := filepath.Join(e.root, filepath.FromSlash(e.src))
	e.s.forget(context.Background(), abs)
	if _, err := e.store.MediaByPath(context.Background(), e.src); err != nil {
		t.Fatalf("soubor na disku je, řádek se nesměl smazat: %v", err)
	}
	if err := os.Remove(abs); err != nil {
		t.Fatal(err)
	}
	e.s.forget(context.Background(), abs)
	if _, err := e.store.MediaByPath(context.Background(), e.src); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("zmizelý soubor se měl odebrat: %v", err)
	}
}
