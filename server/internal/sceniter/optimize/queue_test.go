package optimize_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

func ffmpegOrSkip(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("převod skutečným ffmpeg (-short)")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg není")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe není")
	}
	return ffmpeg
}

func run(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

// Celá cesta souboru frontou se skutečným ffmpeg: Full HD video s DTS 5.1,
// vloženými SRT a ASS a externími titulky v cp1250 → MP4 720p s AAC stereo
// a AC3 5.1, titulky mov_text se správnou češtinou, ASS vedle videa; řádek
// v knihovně zůstane stejný. Pak obnova originálu.
func TestQueueConvertsAndSwapsFile(t *testing.T) {
	ffmpeg := ffmpegOrSkip(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	root := t.TempDir()
	dir := filepath.Join(root, "Filmy", "Film (2020)")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	srt := filepath.Join(tmp, "en.srt")
	ass := filepath.Join(tmp, "en.ass")
	os.WriteFile(srt, []byte("1\n00:00:00,500 --> 00:00:02,000\nHello there\n"), 0o644)
	os.WriteFile(ass, []byte("[Script Info]\nScriptType: v4.00+\n\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize, PrimaryColour, SecondaryColour, OutlineColour, BackColour, Bold, Italic, Underline, StrikeOut, ScaleX, ScaleY, Spacing, Angle, BorderStyle, Outline, Shadow, Alignment, MarginL, MarginR, MarginV, Encoding\nStyle: Default,Arial,20,&H00FFFFFF,&H000000FF,&H00000000,&H00000000,0,0,0,0,100,100,0,0,1,1,0,2,10,10,10,1\n\n[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\nDialogue: 0,0:00:01.00,0:00:02.00,Default,,0,0,0,,{\\an8}SIGN\n"), 0o644)
	src := filepath.Join(dir, "Film.mkv")
	run(t, ffmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=25", "-f", "lavfi", "-i", "sine=f=440:sample_rate=48000",
		"-i", srt, "-i", ass, "-t", "4", "-map", "0:v", "-map", "1:a", "-map", "2", "-map", "3",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-af", "pan=5.1|FL=c0|FR=c0|FC=c0|LFE=c0|BL=c0|BR=c0", "-c:a", "dca", "-strict", "-2",
		"-c:s:0", "srt", "-c:s:1", "ass", "-metadata:s:a:0", "language=cze",
		"-metadata:s:s:0", "language=eng", "-metadata:s:s:1", "language=eng", src)
	// Externí titulky v cp1250: „Příliš žluťoučký kůň“.
	os.WriteFile(filepath.Join(dir, "Film.cs.srt"),
		[]byte("1\r\n00:00:01,000 --> 00:00:03,000\r\nP\xf8\xedli\x9a \x9elu\x9dou\xe8k\xfd k\xf9\xf2\r\n"), 0o644)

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
	queue.SetSchedule(optimize.Schedule{Enabled: true, Days: optimize.EveryDay(0, 0)}) // kdykoli
	queue.Recover(ctx)
	scn.Start(ctx, 0)

	var mediaID uuid.UUID
	waitFor(t, 15*time.Second, "založení souboru", func() bool {
		rec, err := store.MediaByPath(ctx, "Filmy/Film (2020)/Film.mkv")
		if err != nil {
			return false
		}
		mf, err := store.GetMedia(ctx, rec.ID)
		if err != nil || mf.VideoCodec == nil || len(mf.Subtitles) != 1 {
			return false
		}
		mediaID = rec.ID
		return true
	})

	opt := service.NewOptimization(store).WithQueue(queue, scn)
	fast := optimize.DefaultProfile(model.KindMovie)
	fast.Preset = "ultrafast"
	if err := opt.SaveProfile(ctx, model.KindMovie, nil, nil, &fast); err != nil {
		t.Fatal(err)
	}
	res, err := opt.Enqueue(ctx, service.OptimizeQuery{}, service.EnqueueRequest{All: true}, uuid.New())
	if err != nil {
		t.Fatal(err)
	}
	if res.Queued != 1 {
		t.Fatalf("zařazeno %d, přeskočeno %v", res.Queued, res.Skipped)
	}
	// Druhé zařazení téhož souboru se přeskočí.
	if again, _ := opt.Enqueue(ctx, service.OptimizeQuery{}, service.EnqueueRequest{MediaIDs: []uuid.UUID{mediaID}}, uuid.New()); again.Queued != 0 {
		t.Fatal("soubor s rozpracovanou úlohou se zařadil znovu")
	}

	queue.Start(ctx)
	var job storage.OptimizeJob
	waitFor(t, 120*time.Second, "převod a výměna", func() bool {
		jobs, _ := store.ListOptimizeJobs(ctx, nil, 10)
		if len(jobs) != 1 {
			return false
		}
		job = jobs[0]
		if job.State == storage.JobError {
			t.Fatalf("úloha skončila chybou: %s", *job.Error)
		}
		return job.State == storage.JobDone
	})

	mf, err := store.GetMedia(ctx, mediaID)
	if err != nil {
		t.Fatal(err)
	}
	if mf.FilePath != "Filmy/Film (2020)/Film.mp4" {
		t.Fatalf("řádek souboru po výměně: %s", mf.FilePath)
	}
	if deref(mf.Container) != "mp4" || deref(mf.VideoCodec) != "h264" || *mf.Width != 1280 || *mf.Height != 720 {
		t.Fatalf("výsledek: %s %s %v×%v", deref(mf.Container), deref(mf.VideoCodec), *mf.Width, *mf.Height)
	}
	var audio, subs []model.Stream
	for _, s := range mf.Streams {
		switch s.Kind {
		case "audio":
			audio = append(audio, s)
		case "subtitle":
			subs = append(subs, s)
		}
	}
	if len(audio) != 2 || deref(audio[0].Codec) != "aac" || *audio[0].Channels != 2 || !audio[0].IsDefault ||
		deref(audio[1].Codec) != "ac3" || *audio[1].Channels != 6 {
		t.Fatalf("zvukové stopy: %+v", audio)
	}
	if len(subs) != 2 {
		t.Fatalf("titulky v MP4: %+v", subs)
	}
	out := filepath.Join(dir, "Film.mp4")
	text := run(t, ffmpeg, "-hide_banner", "-loglevel", "error", "-i", out, "-map", "0:s:1", "-f", "srt", "-")
	if !strings.Contains(text, "Příliš žluťoučký kůň") {
		t.Fatalf("česká diakritika v titulcích: %q", text)
	}
	for _, rel := range []string{"Film (2020)/Film.en.ass", ".originals/Film (2020)/Film.mkv", ".originals/Film (2020)/Film.cs.srt"} {
		if _, err := os.Stat(filepath.Join(root, "Filmy", rel)); err != nil {
			t.Errorf("chybí %s", rel)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "Filmy", scanner.WorkDir, job.ID.String())); !os.IsNotExist(err) {
		t.Error("pracovní složka zůstala")
	}

	originals, err := opt.Originals(ctx, service.OriginalsQuery{})
	if err != nil || len(originals.Items) != 1 || originals.Items[0].Size == 0 {
		t.Fatalf("originály: %+v %v", originals, err)
	}

	// Obnova originálu: stejný řádek, původní cesta i stopy.
	if err := opt.JobAction(ctx, job.ID, "restore"); err != nil {
		t.Fatal(err)
	}
	mf, err = store.GetMedia(ctx, mediaID)
	if err != nil || mf.FilePath != "Filmy/Film (2020)/Film.mkv" || deref(mf.Container) != "matroska" {
		t.Fatalf("po obnově: %+v %v", mf, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Film.cs.srt")); err != nil {
		t.Error("externí titulky se nevrátily")
	}
	if j, _ := store.GetOptimizeJob(ctx, job.ID); j.State != storage.JobRestored {
		t.Fatalf("stav po obnově: %s", j.State)
	}
	// Události sledování změn (zmizelé MP4, vrácené MKV) řádek nesmažou.
	time.Sleep(1500 * time.Millisecond)
	paths, _ := store.ListMediaPaths(ctx)
	if len(paths) != 1 || paths["Filmy/Film (2020)/Film.mkv"] != mediaID {
		t.Fatalf("knihovna po obnově: %v", paths)
	}
}

// Pád serveru uprostřed výměny: originál už je v .originals, výsledek ještě
// v pracovní složce. Recover ho vrátí a úloha čeká na novou výměnu.
func TestRecoverRollsBackInterruptedSwap(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	conn, err := db.Open(ctx, config.DBConfig{Path: filepath.Join(t.TempDir(), "test.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.MigrateModule(ctx, conn, "sceniter", migrations.FS); err != nil {
		t.Fatal(err)
	}
	store := storage.New(conn)
	src, backup := "Filmy/Film.mkv", "Filmy/.originals/Film.mkv"
	work := scanner.WorkPath(src, uuid.New())
	for _, rel := range []string{backup, work + "/out.mp4"} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(rel), 0o644)
	}
	job := &storage.OptimizeJob{Kind: "movie", Title: "Film", SourcePath: src, SourceSize: 1,
		Profile: []byte(`{}`), Plan: []byte(`{}`)}
	if err := store.InsertOptimizeJob(ctx, job); err != nil {
		t.Fatal(err)
	}
	moves := []storage.FileMove{{From: src, To: backup, Kind: "original"},
		{From: work + "/out.mp4", To: "Filmy/Film.mp4", Kind: "output"}}
	store.UpdateOptimizeJob(ctx, job.ID, nil, storage.JobSwapping, storage.JobUpdate{Moves: &moves})

	optimize.NewRunner(optimize.QueueConfig{}, store, scanner.New(root, store), nil).Recover(ctx)

	if _, err := os.Stat(filepath.Join(root, src)); err != nil {
		t.Fatal("originál se nevrátil na místo")
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(work), "out.mp4")); err != nil {
		t.Fatal("výsledek převodu zmizel")
	}
	if j, _ := store.GetOptimizeJob(ctx, job.ID); j.State != storage.JobReady || len(j.Moves) != 0 {
		t.Fatalf("úloha po obnově: %s %v", j.State, j.Moves)
	}
}

// Vynucená úloha se převede i mimo časové okno a při vypnuté frontě;
// ostatní čekají. Změna rozvrhu platí bez restartu.
func TestForcedJobIgnoresWindowAndDisabledQueue(t *testing.T) {
	ffmpeg := ffmpegOrSkip(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	root := t.TempDir()
	for _, name := range []string{"A", "B", "C"} {
		dir := filepath.Join(root, "Filmy", name+" (2020)")
		os.MkdirAll(dir, 0o755)
		// H.264 + AAC v MKV: stačí přebalit, převod je rychlý.
		run(t, ffmpeg, "-hide_banner", "-loglevel", "error", "-y",
			"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=25", "-f", "lavfi", "-i", "sine=f=440:sample_rate=48000",
			"-t", "2", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", "-ac", "2",
			filepath.Join(dir, name+".mkv"))
	}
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
	// Okno za dvě hodiny – teď se nepřevádí.
	now := time.Now()
	m := now.Hour()*60 + now.Minute()
	queue.SetSchedule(optimize.Schedule{Enabled: true, Days: optimize.EveryDay((m+120)%1440, (m+180)%1440)})
	scn.Start(ctx, 0)
	waitFor(t, 15*time.Second, "založení souborů", func() bool {
		paths, _ := store.ListMediaPaths(ctx)
		return len(paths) == 3
	})
	opt := service.NewOptimization(store).WithQueue(queue, scn)
	if res, err := opt.Enqueue(ctx, service.OptimizeQuery{}, service.EnqueueRequest{All: true}, uuid.New()); err != nil || res.Queued != 3 {
		t.Fatalf("zařazení: %+v %v", res, err)
	}
	queue.Start(ctx)
	jobFor := func(name string) storage.OptimizeJob {
		jobs, _ := store.ListOptimizeJobs(ctx, nil, 10)
		for _, j := range jobs {
			if strings.Contains(j.SourcePath, "/"+name+".mkv") {
				return j
			}
		}
		t.Fatalf("úloha %s chybí", name)
		return storage.OptimizeJob{}
	}
	waitDone := func(name string) {
		waitFor(t, 60*time.Second, "převod "+name, func() bool {
			j := jobFor(name)
			if j.State == storage.JobError {
				t.Fatalf("úloha %s skončila chybou: %s", name, *j.Error)
			}
			return j.State == storage.JobDone
		})
	}

	time.Sleep(500 * time.Millisecond)
	if st := queue.Status(); st.Hold != optimize.HoldWindow {
		t.Fatalf("mimo okno má fronta stát: %+v", st)
	}
	if err := opt.JobAction(ctx, jobFor("A").ID, "force"); err != nil {
		t.Fatal(err)
	}
	waitDone("A")
	if j := jobFor("B"); j.State != storage.JobQueued {
		t.Fatalf("nevynucená úloha mimo okno: %s", j.State)
	}

	// Vypnutá fronta: vynucená se převede i vymění, ostatní ne.
	queue.SetSchedule(optimize.Schedule{Enabled: false})
	if err := opt.JobAction(ctx, jobFor("B").ID, "force"); err != nil {
		t.Fatal(err)
	}
	waitDone("B")
	if j := jobFor("C"); j.State != storage.JobQueued {
		t.Fatalf("nevynucená úloha při vypnuté frontě: %s", j.State)
	}

	// Zapnutí bez okna platí hned.
	queue.SetSchedule(optimize.Schedule{Enabled: true, Days: optimize.EveryDay(0, 0)})
	waitDone("C")
	if jobFor("C").Forced {
		t.Error("nevynucená úloha má příznak forced")
	}
}

func waitFor(t *testing.T, timeout time.Duration, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("nedočkal jsem se: %s", what)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Vyčištění fronty smaže dokončené úlohy kromě hotových s originálem
// (ty jdou ještě obnovit); čekající a běžící zůstanou.
func TestClearFinishedJobs(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(ctx, config.DBConfig{Path: filepath.Join(t.TempDir(), "test.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.MigrateModule(ctx, conn, "sceniter", migrations.FS); err != nil {
		t.Fatal(err)
	}
	store := storage.New(conn)
	backup, empty := "Filmy/.originals/a.mkv", ""
	cases := []struct {
		state  string
		backup *string
		keep   bool
	}{
		{storage.JobQueued, nil, true},
		{storage.JobPaused, nil, true},
		{storage.JobDone, &backup, true},
		{storage.JobDone, &empty, false}, // originál smazaný
		{storage.JobRestored, nil, false},
		{storage.JobError, nil, false},
		{storage.JobCancelled, nil, false},
	}
	ids := make([]uuid.UUID, len(cases))
	for i, c := range cases {
		j := &storage.OptimizeJob{Kind: "movie", Title: "Film", SourcePath: "Filmy/" + c.state + ".mkv", SourceSize: 1,
			Profile: []byte(`{}`), Plan: []byte(`{}`)}
		if err := store.InsertOptimizeJob(ctx, j); err != nil {
			t.Fatal(err)
		}
		ids[i] = j.ID
		if _, err := store.UpdateOptimizeJob(ctx, j.ID, nil, c.state, storage.JobUpdate{BackupPath: c.backup}); err != nil {
			t.Fatal(err)
		}
	}
	opt := service.NewOptimization(store).WithQueue(optimize.NewRunner(optimize.QueueConfig{}, store, nil, nil), nil)
	n, err := opt.ClearFinished(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 4 {
		t.Fatalf("smazáno %d, čekám 4", n)
	}
	for i, c := range cases {
		_, err := store.GetOptimizeJob(ctx, ids[i])
		if kept := err == nil; kept != c.keep {
			t.Fatalf("%s (originál %v): zůstala %v", c.state, c.backup, kept)
		}
	}
}

// Hromadné smazání originálů podle filtru pohledu Originály: soubory
// z .originals zmizí, úlohy zůstanou hotové bez originálu, převedené
// soubory zůstanou. Druhá dávka během běhu → ErrBulkRunning.
func TestBulkDeleteOriginals(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	conn, err := db.Open(ctx, config.DBConfig{Path: filepath.Join(t.TempDir(), "test.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.MigrateModule(ctx, conn, "sceniter", migrations.FS); err != nil {
		t.Fatal(err)
	}
	store := storage.New(conn)
	var backups []string
	for i := range 3 {
		src := fmt.Sprintf("Filmy/Film %d.mkv", i)
		backup := fmt.Sprintf("Filmy/.originals/Film %d.mkv", i)
		target := fmt.Sprintf("Filmy/Film %d.mp4", i)
		for _, rel := range []string{backup, target} {
			p := filepath.Join(root, filepath.FromSlash(rel))
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte(rel), 0o644)
		}
		j := &storage.OptimizeJob{Kind: "movie", Title: fmt.Sprintf("Film %d", i), SourcePath: src, SourceSize: 1,
			Profile: []byte(`{}`), Plan: []byte(`{}`)}
		if err := store.InsertOptimizeJob(ctx, j); err != nil {
			t.Fatal(err)
		}
		moves := []storage.FileMove{{From: src, To: backup, Kind: "original"}}
		size := int64(10)
		if _, err := store.UpdateOptimizeJob(ctx, j.ID, nil, storage.JobDone,
			storage.JobUpdate{Moves: &moves, BackupPath: &backup, TargetPath: &target, BackupSize: &size}); err != nil {
			t.Fatal(err)
		}
		backups = append(backups, backup)
	}
	scn := scanner.New(root, store)
	queue := optimize.NewRunner(optimize.QueueConfig{}, store, scn, nil)
	opt := service.NewOptimization(store).WithQueue(queue, scn)

	// Běžící dávka (blokovaná) nepustí druhou; zastavení ji ukončí.
	started, release := make(chan struct{}, 2), make(chan struct{})
	if err := queue.Bulk("test", []uuid.UUID{uuid.New(), uuid.New()}, func(context.Context, uuid.UUID) error {
		started <- struct{}{}
		<-release
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	<-started
	if _, err := opt.Bulk(ctx, service.BulkRequest{Action: "delete_original",
		Filter: &service.BulkFilter{Originals: true}}); !errors.Is(err, service.ErrBulkRunning) {
		t.Fatalf("druhá dávka: %v", err)
	}
	queue.CancelBulk()
	close(release)
	waitFor(t, 5*time.Second, "zastavení dávky", func() bool { return !queue.BulkStatus().Running })
	if st := queue.BulkStatus(); !st.Cancelled || st.Done != 1 {
		t.Fatalf("zastavená dávka %+v", st)
	}

	res, err := opt.Bulk(ctx, service.BulkRequest{Action: "delete_original", Filter: &service.BulkFilter{Originals: true}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 3 {
		t.Fatalf("dávka %d úloh", res.Total)
	}
	waitFor(t, 5*time.Second, "smazání originálů", func() bool { return !queue.BulkStatus().Running })
	if st := queue.BulkStatus(); st.Done != 3 || st.Failed != 0 || st.Action != "delete_original" {
		t.Fatalf("dávka %+v", st)
	}
	for _, b := range backups {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(b))); !os.IsNotExist(err) {
			t.Fatalf("%s zůstal", b)
		}
	}
	orig, err := opt.Originals(ctx, service.OriginalsQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if orig.Total != 0 || orig.Bulk == nil || orig.Bulk.Done != 3 {
		t.Fatalf("originály po dávce: %d, dávka %+v", orig.Total, orig.Bulk)
	}
	// Stejná dávka znovu: nic k provedení.
	if _, err := opt.Bulk(ctx, service.BulkRequest{Action: "delete_original",
		Filter: &service.BulkFilter{Originals: true}}); !errors.Is(err, service.ErrInvalid) {
		t.Fatalf("prázdná dávka: %v", err)
	}
	// Úloha v jiném stavu se přeskočí, nespadne.
	jobs, _ := opt.Jobs(ctx, service.JobsQuery{})
	if _, err := opt.Bulk(ctx, service.BulkRequest{Action: "pause", JobIDs: []uuid.UUID{jobs.Jobs[0].ID}}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 5*time.Second, "pozastavení", func() bool { return !queue.BulkStatus().Running })
	if st := queue.BulkStatus(); st.Skipped != 1 || st.Failed != 0 {
		t.Fatalf("hotovou úlohu nejde pozastavit – má se přeskočit: %+v", st)
	}
}

// Rozvrh po dnech: okno přes půlnoc patří ke dni začátku, vypnutý den
// nepřevádí, celý den převádí kdykoli.
func TestScheduleAllows(t *testing.T) {
	s := optimize.Schedule{Enabled: true, Days: optimize.EveryDay(22*60, 6*60)}
	s.Days[4] = optimize.DayWindow{On: false} // pátek nic
	s.Days[5] = optimize.DayWindow{On: true}  // sobota celý den
	s.Days[6] = optimize.DayWindow{On: true, Start: 8 * 60, End: 12 * 60}
	at := func(day, h, m int) time.Time { // 2026-12-14 je pondělí
		return time.Date(2026, 12, 14+day, h, m, 0, 0, time.Local)
	}
	cases := []struct {
		day, h, m int
		want      bool
	}{
		{0, 23, 0, true},  // pondělí večer
		{0, 12, 0, false}, // pondělí poledne
		{1, 5, 59, true},  // úterý ráno – pondělní okno přes půlnoc
		{1, 6, 0, false},
		{4, 23, 0, false}, // pátek vypnutý
		{5, 3, 0, true},   // sobota celý den
		{5, 15, 0, true},
		{6, 3, 0, false}, // neděle: celý sobotní den nepřetéká
		{6, 9, 0, true},
		{6, 13, 0, false},
	}
	for _, c := range cases {
		if got := s.Allows(at(c.day, c.h, c.m)); got != c.want {
			t.Errorf("den %d %02d:%02d: %v, čekáno %v", c.day, c.h, c.m, got, c.want)
		}
	}
	// Od pátku 22:00 (pátek vypnutý): sobota dá 24 h, zbylé 2 h neděle
	// od 8:00 – konec v neděli v 10:00.
	end, ok := s.AvailableUntil(at(4, 22, 0), 26*3600)
	if !ok || !end.Equal(at(6, 10, 0)) {
		t.Errorf("konec %v %v", end, ok)
	}
	if _, ok := (optimize.Schedule{}).AvailableUntil(at(0, 0, 0), 60); ok {
		t.Error("prázdný rozvrh nemá nikdy skončit")
	}
}
