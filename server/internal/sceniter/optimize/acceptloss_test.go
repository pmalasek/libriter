package optimize_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/optimize"
)

// „Převést i tak“ se skutečným ffmpeg: 10bit H.264 se zvukem 7.1 → H.264
// 8 bitů, AAC stereo a AC3 5.1.
func TestAcceptLossSurround71(t *testing.T) {
	ffmpeg := ffmpegOrSkip(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "src.mkv")
	run(t, ffmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=1280x720:rate=25", "-f", "lavfi", "-i", "sine=f=440:sample_rate=48000",
		"-t", "2", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p10le",
		"-af", "pan=7.1|c0=c0|c1=c0|c2=c0|c3=c0|c4=c0|c5=c0|c6=c0|c7=c0",
		"-c:a", "aac", "-metadata:s:a:0", "language=cze", src)

	codec, pix, container := "h264", "yuv420p10le", "matroska"
	w, h, ch := 1280, 720, 8
	acodec, lang := "aac", "cs"
	mf := model.MediaFile{Container: &container, VideoCodec: &codec, PixFmt: &pix,
		Width: &w, Height: &h, ProbeVersion: 2, Streams: []model.Stream{
			{Index: 0, Kind: "video", Codec: &codec},
			{Index: 1, Kind: "audio", Codec: &acodec, Channels: &ch, Language: &lang, IsDefault: true},
		}}
	p := optimize.DefaultProfile(model.KindMovie)
	p.Preset = "ultrafast"
	if plan := optimize.Analyze(mf, p, "cs"); plan.Action != optimize.ActionReview {
		t.Fatalf("bez souhlasu %s", plan.Action)
	}
	plan := optimize.AnalyzeWith(mf, p, "cs", optimize.Options{AcceptLoss: true})
	if plan.Action != optimize.ActionConvert || !slices.Contains(plan.Lossy, optimize.LossSurround) {
		t.Fatalf("plán %s, ztráty %v", plan.Action, plan.Lossy)
	}
	args := optimize.Command(plan, p, mf, optimize.Inputs{Source: src, WorkDir: dir})
	cmd := exec.CommandContext(context.Background(), ffmpeg, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, out)
	}
	out := run(t, "ffprobe", "-v", "error", "-show_entries", "stream=codec_name,channels,pix_fmt",
		"-of", "csv=p=0", filepath.Join(dir, optimize.OutputName))
	lines := strings.Fields(out)
	want := []string{"h264,yuv420p", "aac,2", "ac3,6"}
	if !slices.Equal(lines, want) {
		t.Fatalf("výsledek %v, chci %v", lines, want)
	}
}

// PGS se vyjme beze změny do .sup (ffmpeg PGS vyrobit neumí, ověří se příkaz).
func TestExtractCommandSup(t *testing.T) {
	args := strings.Join(optimize.ExtractCommand("/v/in.mkv", 3, optimize.OpExtractSup, "/w"), " ")
	if !strings.Contains(args, "-map 0:3 -c:s copy -f sup /w/sub-3.sup") {
		t.Fatalf("příkaz %s", args)
	}
	args = strings.Join(optimize.ExtractCommand("/v/in.mkv", 2, "extract", "/w"), " ")
	if !strings.Contains(args, "-map 0:2 -c:s ass -f ass /w/ass-2.ass") {
		t.Fatalf("příkaz %s", args)
	}
}
