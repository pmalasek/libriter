package optimize_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"mediater/internal/core/config"
	"mediater/internal/core/db"
	"mediater/internal/sceniter/migrations"
	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/optimize"
	"mediater/internal/sceniter/scanner"
	"mediater/internal/sceniter/service"
	"mediater/internal/sceniter/storage"
)

// AVI, jehož hlavička uvádí kratší délku, než soubor skutečně má (na
// produkci MASH: 1442,6 s v hlavičce, 1467,0 s obsahu). Výsledek převodu má
// skutečnou délku; kontrola ji porovná se změřenou délkou originálu
// a soubor vymění.
func TestQueueMeasuresSourceWhenHeaderDurationIsWrong(t *testing.T) {
	ffmpeg := ffmpegOrSkip(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	root := t.TempDir()
	dir := filepath.Join(root, "Filmy", "Mash (1972)")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	run(t, ffmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=25", "-f", "lavfi", "-i", "sine=f=440:sample_rate=44100",
		"-t", "8", "-c:v", "mpeg4", "-q:v", "5", "-c:a", "libmp3lame", "-b:a", "128k", "-ac", "2",
		filepath.Join(dir, "Mash.avi"))

	conn, err := db.Open(ctx, config.DBConfig{Path: filepath.Join(t.TempDir(), "test.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.MigrateModule(ctx, conn, "sceniter", migrations.FS); err != nil {
		t.Fatal(err)
	}
	store := storage.New(conn)
	if _, err := store.CreateLibrary(ctx, storage.LibraryInput{Dir: "Filmy", Name: "Filmy", Kind: model.KindMovie,
		Language: "cs", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	scn := scanner.New(root, store)
	queue := optimize.NewRunner(optimize.QueueConfig{}, store, scn, nil)
	queue.SetSchedule(optimize.Schedule{Enabled: true, Days: optimize.EveryDay(0, 0)})
	scn.Start(ctx, 0)
	waitFor(t, 15*time.Second, "založení souboru", func() bool {
		paths, _ := store.ListMediaPaths(ctx)
		return len(paths) == 1
	})
	// Hlavička „říká“ 5,5 s, obsah má 8 s (rozdíl nad tolerancí 2 s).
	if _, err := conn.ExecContext(ctx, `UPDATE sc_media_files SET duration_sec = 5.5`); err != nil {
		t.Fatal(err)
	}

	opt := service.NewOptimization(store).WithQueue(queue, scn)
	fast := optimize.DefaultProfile(model.KindMovie)
	fast.Preset = "ultrafast"
	if err := opt.SaveProfile(ctx, model.KindMovie, nil, nil, &fast); err != nil {
		t.Fatal(err)
	}
	if res, err := opt.Enqueue(ctx, service.OptimizeQuery{}, service.EnqueueRequest{All: true}, uuid.New()); err != nil || res.Queued != 1 {
		t.Fatalf("zařazení: %+v %v", res, err)
	}
	queue.Start(ctx)
	waitFor(t, 60*time.Second, "převod a výměna", func() bool {
		jobs, _ := store.ListOptimizeJobs(ctx, nil, 10)
		if len(jobs) != 1 {
			return false
		}
		if jobs[0].State == storage.JobError {
			t.Fatalf("úloha skončila chybou: %s", *jobs[0].Error)
		}
		return jobs[0].State == storage.JobDone
	})
}

func TestSameDuration(t *testing.T) {
	for _, c := range []struct {
		out, src float64
		want     bool
	}{
		{1467.0, 1442.6, false}, // MASH: 24 s nad 1 %
		{1467.0, 1467.01, true},
		{101.9, 100, true}, // 2 s
		{97.9, 100, false},
		{7240, 7200, true}, // 1 % ze 2 h
		{7300, 7200, false},
	} {
		if got := optimize.SameDuration(c.out, c.src); got != c.want {
			t.Errorf("SameDuration(%v, %v) = %v", c.out, c.src, got)
		}
	}
}
