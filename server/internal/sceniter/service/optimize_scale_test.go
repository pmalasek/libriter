package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/optimize"
	"mediater/internal/sceniter/scanner"
	"mediater/internal/sceniter/storage"
)

// scaleLibrary založí syntetickou knihovnu: movies filmů a shows seriálů
// po eps dílech; třetina filmů Xvid, třetina Full HD H.264, třetina hotová.
func scaleLibrary(tb testing.TB, e *env, movies, shows, eps int) {
	tb.Helper()
	ctx := context.Background()
	now := time.Now()
	probes := []*storage.Probe{
		probeOf("avi", "mpeg4", 640, 272, aud(1, "mp3", 2)),
		probeOf("mkv", "h264", 1920, 1080, aud(1, "ac3", 6)),
		probeOf("mp4", "h264", 1280, 720, aud(1, "aac", 2)),
	}
	for i := range movies {
		title := fmt.Sprintf("Film %05d", i)
		id, err := e.store.EnsureMovie(ctx, storage.MovieKey{LibraryID: e.movieLib, SourceKey: "Filmy/" + title, Title: title})
		if err != nil {
			tb.Fatal(err)
		}
		if _, err := e.store.SaveMedia(ctx, storage.SaveMediaInput{FilePath: "Filmy/" + title + "/film.mkv", MovieID: &id,
			SizeBytes: int64(1+i%7) << 30, ModTime: now, Probe: probes[i%3]}); err != nil {
			tb.Fatal(err)
		}
	}
	for s := range shows {
		show := fmt.Sprintf("Seriál %03d", s)
		for n := range eps {
			id, err := e.store.EnsureEpisode(ctx, storage.EpisodeKey{LibraryID: e.showLib, ShowKey: "Seriály/" + show,
				ShowTitle: show, Season: 1, Episode: n + 1})
			if err != nil {
				tb.Fatal(err)
			}
			if _, err := e.store.SaveMedia(ctx, storage.SaveMediaInput{FilePath: fmt.Sprintf("Seriály/%s/S01E%02d.mkv", show, n+1),
				EpisodeID: &id, SizeBytes: 700 << 20, ModTime: now, Probe: probes[(s+n)%3]}); err != nil {
				tb.Fatal(err)
			}
		}
	}
}

// Knihovna s 10 000 soubory: první analýza, stránka z cache, seskupení
// podle seriálů, zařazení tisíců souborů a stránka fronty. Cíle: první
// výpočet < 2 s, stránka z cache < 50 ms, fronta < 50 ms.
//
//	go test ./internal/sceniter/service -run '^$' -bench OptimizationScale -benchtime 20x
func BenchmarkOptimizationScale(b *testing.B) {
	e := newEnv(b)
	ctx := context.Background()
	start := time.Now()
	scaleLibrary(b, e, 8000, 100, 20)
	b.Logf("založení 10 000 souborů: %v", time.Since(start))

	root := b.TempDir()
	for _, dir := range []string{"Filmy", "Seriály"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			b.Fatal(err)
		}
	}
	queue := optimize.NewRunner(optimize.QueueConfig{}, e.store, scanner.New(root, e.store), nil)
	o := NewOptimization(e.store).WithQueue(queue, scanner.New(root, e.store))

	b.Run("first", func(b *testing.B) {
		for b.Loop() {
			o.Invalidate()
			if _, err := o.List(ctx, OptimizeQuery{}); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("page", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			if _, err := o.List(ctx, OptimizeQuery{Page: 1 + i%20, Search: "film"}); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("shows", func(b *testing.B) {
		for b.Loop() {
			if _, err := o.Shows(ctx, OptimizeQuery{}); err != nil {
				b.Fatal(err)
			}
		}
	})

	start = time.Now()
	res, err := o.Enqueue(ctx, OptimizeQuery{}, EnqueueRequest{All: true}, e.userID)
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("zařazení %d souborů: %v (přeskočeno %v)", res.Queued, time.Since(start), res.Skipped)
	if res.Queued < 5000 {
		b.Fatalf("zařazeno jen %d", res.Queued)
	}

	b.Run("queue", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			if _, err := o.Jobs(ctx, JobsQuery{States: []string{storage.JobQueued}, Page: 1 + i%50}); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("rescore", func(b *testing.B) {
		for b.Loop() {
			if err := o.Rescore(ctx); err != nil {
				b.Fatal(err)
			}
		}
	})
}

// Zařazení po dávkách: druhé zařazení stejných souborů nic nepřidá a skóre
// úloh odpovídá doporučení.
func TestEnqueueBatchesAndScores(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	scaleLibrary(t, e, 1200, 0, 0)
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "Filmy"), 0o755)
	queue := optimize.NewRunner(optimize.QueueConfig{}, e.store, scanner.New(root, e.store), nil)
	o := NewOptimization(e.store).WithQueue(queue, scanner.New(root, e.store))

	res, err := o.Enqueue(ctx, OptimizeQuery{}, EnqueueRequest{All: true}, e.userID)
	if err != nil {
		t.Fatal(err)
	}
	if res.Queued != 800 {
		t.Fatalf("zařazeno %d, čekáno 800 (Xvid a Full HD)", res.Queued)
	}
	again, err := o.Enqueue(ctx, OptimizeQuery{}, EnqueueRequest{All: true}, e.userID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Queued != 0 || again.Skipped[SkipQueued] != 800 {
		t.Fatalf("druhé zařazení %+v", again)
	}
	// Zařazené soubory v doporučeních nejsou, jen se spočítají.
	list, err := o.List(ctx, OptimizeQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if list.Queued != 800 || list.Total != 0 || list.Counts.Action["convert"] != 0 || list.Counts.Action["none"] != 400 {
		t.Fatalf("doporučení po zařazení: ve frontě %d, celkem %d, počty %v", list.Queued, list.Total, list.Counts.Action)
	}
	if all, err := o.List(ctx, OptimizeQuery{Action: "all"}); err != nil || all.Total != 400 || all.Queued != 800 {
		t.Fatalf("vše po zařazení: %v %+v", err, all)
	}
	jobs, err := o.Jobs(ctx, JobsQuery{States: []string{"queued"}, PerPage: 10})
	if err != nil {
		t.Fatal(err)
	}
	if jobs.Total != 800 || len(jobs.Jobs) != 10 || jobs.Counts["queued"] != 800 {
		t.Fatalf("fronta: celkem %d, stránka %d, počty %v", jobs.Total, len(jobs.Jobs), jobs.Counts)
	}
	for i, j := range jobs.Jobs {
		if j.Plan != nil || j.Profile != nil {
			t.Fatal("výpis fronty nemá posílat plán a profil")
		}
		if j.Score <= 0 || i > 0 && j.Score > jobs.Jobs[i-1].Score {
			t.Fatalf("pořadí podle skóre: %v", jobs.Jobs[i].Score)
		}
	}
	if jobs.Summary.Pending != 800 || jobs.Summary.RemainingSeconds <= 0 {
		t.Fatalf("souhrn %+v", jobs.Summary)
	}
	// Výchozí okno 00:00–06:00: konec podle rozvrhu dnů.
	if jobs.Summary.FinishAt == nil || !jobs.Summary.FinishAt.After(time.Now()) {
		t.Fatalf("konec fronty %v", jobs.Summary.FinishAt)
	}
	// Druhá stránka navazuje.
	next, err := o.Jobs(ctx, JobsQuery{States: []string{"queued"}, PerPage: 10, Page: 2})
	if err != nil {
		t.Fatal(err)
	}
	if next.Jobs[0].ID == jobs.Jobs[0].ID || next.Jobs[0].Score > jobs.Jobs[9].Score {
		t.Fatal("druhá stránka nenavazuje")
	}
	if err := o.Rescore(ctx); err != nil {
		t.Fatal(err)
	}
	// Uložení profilu zneplatní cache: soubory 720p pak nejsou hotové.
	_, gen, _ := o.cache.get("")
	if err := o.SaveProfile(ctx, "movie", nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, g, ok := o.cache.get(""); ok || g == gen {
		t.Fatal("uložení profilu nezneplatnilo cache")
	}
}

// „Převést i tak“: soubor k ruční kontrole (PGS titulky) má plán se
// souhlasem se ztrátou; bez accept_loss se přeskočí, s ním se zařadí
// s tímto plánem.
func TestEnqueueAcceptLoss(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	pgs, lang := "hdmv_pgs_subtitle", "cs"
	p := probeOf("matroska", "h264", 1280, 720, aud(1, "ac3", 6),
		model.Stream{Index: 2, Kind: "subtitle", Codec: &pgs, Language: &lang})
	p.PixFmt = "yuv420p10le"
	id := e.mediaWith(t, "Titanic", "Filmy/Titanic.mkv", p)
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "Filmy"), 0o755)
	queue := optimize.NewRunner(optimize.QueueConfig{}, e.store, scanner.New(root, e.store), nil)
	o := NewOptimization(e.store).WithQueue(queue, scanner.New(root, e.store))

	list, err := o.List(ctx, OptimizeQuery{Action: "review"})
	if err != nil || list.Total != 1 {
		t.Fatalf("k ruční kontrole: %v %+v", err, list)
	}
	fp := list.Items[0].ForcePlan
	if fp == nil || fp.Action != optimize.ActionConvert || fp.Subtitles[0].Op != optimize.OpExtractSup {
		t.Fatalf("plán převést i tak: %+v", fp)
	}

	res, err := o.Enqueue(ctx, OptimizeQuery{}, EnqueueRequest{MediaIDs: []uuid.UUID{id}}, e.userID)
	if err != nil || res.Queued != 0 || res.Skipped[SkipReview] != 1 {
		t.Fatalf("bez souhlasu: %v %+v", err, res)
	}
	res, err = o.Enqueue(ctx, OptimizeQuery{}, EnqueueRequest{MediaIDs: []uuid.UUID{id}, AcceptLoss: true}, e.userID)
	if err != nil || res.Queued != 1 {
		t.Fatalf("se souhlasem: %v %+v", err, res)
	}
	jobs, err := o.Jobs(ctx, JobsQuery{PerPage: 10})
	if err != nil || jobs.Total != 1 || jobs.Jobs[0].Score <= 0 {
		t.Fatalf("fronta: %v %+v", err, jobs)
	}
	job, err := e.store.GetOptimizeJob(ctx, jobs.Jobs[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	var plan optimize.Plan
	if err := json.Unmarshal(job.Plan, &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Action != optimize.ActionConvert || plan.Subtitles[0].Op != optimize.OpExtractSup || plan.Video.Op != optimize.OpEncode {
		t.Fatalf("uložený plán: %+v", plan)
	}
	// Zařazený soubor už mezi doporučeními (ani k ruční kontrole) není.
	if list, err := o.List(ctx, OptimizeQuery{Action: "review"}); err != nil || list.Total != 0 || list.Queued != 1 {
		t.Fatalf("po zařazení: %v %+v", err, list)
	}
}
