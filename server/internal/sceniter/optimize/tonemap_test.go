package optimize_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/optimize"
)

// HDR10 (HEVC 10 bitů, PQ, BT.2020) se skutečným ffmpeg převede tone
// mappingem na SDR H.264 720p s barvami BT.709.
func TestToneMapHDR10(t *testing.T) {
	ffmpeg := ffmpegOrSkip(t)
	if out, _ := exec.Command(ffmpeg, "-hide_banner", "-filters").Output(); !strings.Contains(string(out), " zscale ") ||
		!strings.Contains(string(out), " tonemap ") {
		t.Skip("ffmpeg bez zscale / tonemap")
	}
	if out, _ := exec.Command(ffmpeg, "-hide_banner", "-encoders").Output(); !strings.Contains(string(out), "libx265") {
		t.Skip("ffmpeg bez libx265 (zdroj HDR10)")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "hdr.mkv")
	run(t, ffmpeg, "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=25", "-f", "lavfi", "-i", "sine=f=440:sample_rate=48000",
		"-t", "2", "-c:v", "libx265", "-preset", "ultrafast", "-pix_fmt", "yuv420p10le",
		"-x265-params", "log-level=error:colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc",
		"-color_primaries", "bt2020", "-color_trc", "smpte2084", "-colorspace", "bt2020nc",
		"-c:a", "aac", "-metadata:s:a:0", "language=cze", src)

	codec, pix, transfer, container := "hevc", "yuv420p10le", "smpte2084", "matroska"
	w, h, ch := 1920, 1080, 2
	acodec, lang := "aac", "cs"
	mf := model.MediaFile{Container: &container, VideoCodec: &codec, PixFmt: &pix, ColorTransfer: &transfer,
		Width: &w, Height: &h, ProbeVersion: 2, Streams: []model.Stream{
			{Index: 0, Kind: "video", Codec: &codec},
			{Index: 1, Kind: "audio", Codec: &acodec, Channels: &ch, Language: &lang, IsDefault: true},
		}}
	p := optimize.DefaultProfile(model.KindMovie)
	p.Preset = "ultrafast"
	plan := optimize.Analyze(mf, p, "cs")
	if plan.Action != optimize.ActionConvert || plan.Video.ToneMap != "smpte2084" {
		t.Fatalf("plán %s, tone map %q, důvody %v", plan.Action, plan.Video.ToneMap, plan.Reasons)
	}
	args := optimize.Command(plan, p, mf, optimize.Inputs{Source: src, WorkDir: dir})
	cmd := exec.CommandContext(context.Background(), ffmpeg, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg %v: %v\n%s", args, err, out)
	}
	out := run(t, "ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries",
		"stream=codec_name,width,height,pix_fmt,color_transfer,color_primaries,color_space", "-of", "default=nw=1",
		filepath.Join(dir, optimize.OutputName))
	for _, want := range []string{"codec_name=h264", "width=1280", "height=720", "pix_fmt=yuv420p",
		"color_transfer=bt709", "color_primaries=bt709", "color_space=bt709"} {
		if !strings.Contains(out, want) {
			t.Fatalf("výsledek nemá %s:\n%s", want, out)
		}
	}
}
