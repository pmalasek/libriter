package scanner

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"mediater/internal/core/config"
	"mediater/internal/core/db"
	"mediater/internal/sceniter/migrations"
	"mediater/internal/sceniter/storage"
)

// fakeFFprobe zapíše skript, který vypíše pevný výstup ffprobe.
func fakeFFprobe(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "ffprobe")
	script := `#!/bin/sh
cat <<'JSON'
{"format":{"format_name":"matroska,webm","duration":"60.0","bit_rate":"1000000"},
 "streams":[{"index":0,"codec_type":"video","codec_name":"h264","width":1280,"height":720,"pix_fmt":"yuv420p"},
            {"index":1,"codec_type":"audio","codec_name":"aac","channels":2}]}
JSON
`
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// Soubory se staršími údaji (probe_version 1) se znovu prozkoumají bez
// změny na disku; zastavení během čekání na průchod nic nezpracuje.
func TestReprobeOldProbeVersion(t *testing.T) {
	ctx := context.Background()
	conn, err := db.Open(ctx, config.DBConfig{Path: filepath.Join(t.TempDir(), "test.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := db.MigrateModule(ctx, conn, "sceniter", migrations.FS); err != nil {
		t.Fatal(err)
	}
	store := storage.New(conn)
	root := t.TempDir()
	touch(t, root, "Filmy/Starý (2001).mkv")
	touch(t, root, "Filmy/Nový (2002).mkv")
	addLibrary(t, store, "Filmy", "movie")
	s := New(root, store)
	s.ffprobe = fakeFFprobe(t)
	reprobeWait = 10 * time.Millisecond
	var changes atomic.Int32
	s.OnChange = func() { changes.Add(1) }

	scanOnce(t, s)
	waitIdle := func() ReprobeStatus {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if st := s.ReprobeStatus(); !st.Running {
				return st
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal("znovuprozkoumání nedoběhlo")
		return ReprobeStatus{}
	}
	waitIdle()
	if n, err := store.CountMediaNeedingReprobe(ctx); err != nil || n != 0 {
		t.Fatalf("po průchodu se staršími údaji %d %v", n, err)
	}

	// Starší údaje u jednoho souboru, bez stop.
	if _, err := conn.ExecContext(ctx, `UPDATE sc_media_files SET probe_version = 1, video_codec = NULL WHERE file_path = 'Filmy/Starý (2001).mkv'`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `DELETE FROM sc_streams WHERE media_file_id = (SELECT id FROM sc_media_files WHERE file_path = 'Filmy/Starý (2001).mkv')`); err != nil {
		t.Fatal(err)
	}

	// Během průchodu knihovnou čeká; zastavení nic nezpracuje a samo se
	// pak nespustí.
	if !s.begin("test") {
		t.Fatal("průchod už běží")
	}
	if err := s.Reprobe(); err != nil {
		t.Fatal(err)
	}
	if err := s.Reprobe(); err != ErrReprobeRunning {
		t.Fatalf("druhé spuštění: %v", err)
	}
	s.CancelReprobe()
	if st := waitIdle(); !st.Cancelled || st.Done != 0 || st.Total != 1 {
		t.Fatalf("zastavené: %+v", st)
	}
	s.statusMu.Lock()
	s.status.Running = false
	s.statusMu.Unlock()
	s.reprobeAfterScan()
	if st := s.ReprobeStatus(); st.Running {
		t.Fatal("ručně zastavené se po průchodu nemá spustit samo")
	}

	before := changes.Load()
	if err := s.Reprobe(); err != nil {
		t.Fatal(err)
	}
	st := waitIdle()
	if st.Done != 1 || st.Failed != 0 || st.Total != 1 || st.Cancelled {
		t.Fatalf("průběh %+v", st)
	}
	if n, _ := store.CountMediaNeedingReprobe(ctx); n != 0 {
		t.Fatalf("zbývá %d", n)
	}
	var codec string
	var streams int
	if err := conn.QueryRowContext(ctx, `
		SELECT mf.video_codec, (SELECT COUNT(*) FROM sc_streams WHERE media_file_id = mf.id)
		FROM sc_media_files mf WHERE file_path = 'Filmy/Starý (2001).mkv'`).Scan(&codec, &streams); err != nil {
		t.Fatal(err)
	}
	if codec != "h264" || streams != 2 {
		t.Fatalf("údaje po znovuprozkoumání: %q, stop %d", codec, streams)
	}
	if changes.Load() <= before {
		t.Fatal("změna se neohlásila (cache analýzy by zůstala stará)")
	}
	if got := s.Status().Reprobe; got.Done != 1 {
		t.Fatalf("stav scanneru: %+v", got)
	}
}
