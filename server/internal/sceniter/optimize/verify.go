package optimize

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"

	"mediater/internal/sceniter/storage"
)

// ErrNotSmaller: převod jen kvůli místu nedal menší soubor – nevymění se.
var ErrNotSmaller = errors.New("výsledek není menší než originál")

// Verify porovná výsledek převodu (ffprobe out) s plánem: kontejner, obraz,
// rozměry, zvukové stopy (kodek, kanály, jazyk), titulky a délku. srcSize
// a outSize hlídají převod jen kvůli místu.
func Verify(out *storage.Probe, plan Plan, srcDuration float64, srcSize, outSize int64) error {
	if out == nil {
		return errors.New("výsledek nejde prozkoumat")
	}
	if out.Error != "" {
		return fmt.Errorf("ffprobe výsledku: %s", out.Error)
	}
	if out.Container != "mp4" {
		return fmt.Errorf("kontejner výsledku je %q, ne mp4", out.Container)
	}
	if plan.Video.Op == OpEncode {
		if out.VideoCodec != "h264" {
			return fmt.Errorf("obraz výsledku je %q, ne h264", out.VideoCodec)
		}
		if strings.Contains(out.PixFmt, "10") {
			return fmt.Errorf("obraz výsledku má %s, ne 8 bitů", out.PixFmt)
		}
		if out.Width != plan.Video.Width || out.Height != plan.Video.Height {
			return fmt.Errorf("rozměry výsledku %d×%d, plán %d×%d", out.Width, out.Height, plan.Video.Width, plan.Video.Height)
		}
	}

	var gotAudio, gotSubs int
	ai := 0
	for _, st := range out.Streams {
		switch st.Kind {
		case "audio":
			gotAudio++
			if ai < len(plan.Audio) {
				want := plan.Audio[ai]
				if deref(st.Codec) != want.Codec {
					return fmt.Errorf("zvuková stopa %d je %s, plán %s", ai+1, deref(st.Codec), want.Codec)
				}
				if want.Channels > 0 && st.Channels != nil && *st.Channels != want.Channels {
					return fmt.Errorf("zvuková stopa %d má %d kanálů, plán %d", ai+1, *st.Channels, want.Channels)
				}
				if want.Default != st.IsDefault {
					return fmt.Errorf("zvuková stopa %d: příznak výchozí nesedí s plánem", ai+1)
				}
			}
			ai++
		case "subtitle":
			gotSubs++
			if deref(st.Codec) != "mov_text" {
				return fmt.Errorf("titulky výsledku jsou %s, ne mov_text", deref(st.Codec))
			}
		}
	}
	if gotAudio != len(plan.Audio) {
		return fmt.Errorf("výsledek má %d zvukových stop, plán %d", gotAudio, len(plan.Audio))
	}
	wantSubs := 0
	for _, s := range plan.Subtitles {
		if s.Op == "mov_text" {
			wantSubs++
		}
	}
	if gotSubs != wantSubs {
		return fmt.Errorf("výsledek má %d titulkových stop, plán %d", gotSubs, wantSubs)
	}
	if srcDuration > 0 && !SameDuration(out.DurationSec, srcDuration) {
		return fmt.Errorf("délka výsledku %.1f s, originál %.1f s", out.DurationSec, srcDuration)
	}
	if plan.Priority == PrioritySpace && outSize >= srcSize {
		return fmt.Errorf("%w (%d ≥ %d B)", ErrNotSmaller, outSize, srcSize)
	}
	return nil
}

// SameDuration řekne, jestli délka výsledku odpovídá originálu
// (tolerance 2 s nebo 1 %, co je víc).
func SameDuration(out, src float64) bool {
	return math.Abs(out-src) <= math.Max(2, src*0.01)
}

// DecodeCheck dekóduje začátek a konec výsledku (každý úsek sample s).
// Chyba dekodéru znamená poškozený výstup – soubor se nevymění.
func DecodeCheck(ctx context.Context, ffmpeg, path string, duration, sample float64) error {
	starts := []float64{0}
	if duration > 2*sample {
		starts = append(starts, duration-sample)
	}
	for _, from := range starts {
		args := []string{"-nostdin", "-hide_banner", "-v", "error", "-xerror"}
		if from > 0 {
			args = append(args, "-ss", strconv.FormatFloat(from, 'f', 3, 64))
		}
		args = append(args, "-protocol_whitelist", "file", "-i", path,
			"-t", strconv.FormatFloat(sample, 'f', 0, 64), "-map", "0:v:0?", "-map", "0:a?", "-f", "null", "-")
		var stderr bytes.Buffer
		cmd := exec.CommandContext(ctx, ffmpeg, args...)
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("kontrolní dekódování od %.0f s: %v: %s", from, err, tail(stderr.String(), 500))
		}
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("kontrolní dekódování od %.0f s: %s", from, tail(msg, 500))
		}
	}
	return nil
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}
