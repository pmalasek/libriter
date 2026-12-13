package optimize

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/scanner"
)

// Názvy souborů v pracovní složce úlohy. Jsou pevné, aby výměna po
// restartu serveru našla výsledek jen podle plánu.
const OutputName = "out.mp4"

// ExtractName je soubor vyjmutých titulků vložené stopy idx: ASS (op
// "extract"), nebo PGS (OpExtractSup).
func ExtractName(idx int, op string) string {
	if op == OpExtractSup {
		return fmt.Sprintf("sub-%d.sup", idx)
	}
	return fmt.Sprintf("ass-%d.ass", idx)
}

// extracts řekne, jestli titulky plánu jdou vedle videa.
func extracts(op string) bool { return op == "extract" || op == OpExtractSup }

// ExternalName je UTF-8 kopie externích titulků (vstup převodu).
func ExternalName(id uuid.UUID, format string) string {
	return "ext-" + id.String() + "." + format
}

// Inputs jsou soubory převodu.
type Inputs struct {
	Source string // absolutní cesta ke zdroji
	// External: ID externích titulků → absolutní cesta k jejich UTF-8 kopii.
	External map[uuid.UUID]string
	WorkDir  string // absolutní cesta k pracovní složce
	Threads  int    // 0 = podle ffmpeg
}

// iso6392 převádí ISO 639-1 na trojpísmenný kód, který MP4 ukládá.
var iso6392 = map[string]string{
	"cs": "cze", "sk": "slo", "en": "eng", "de": "ger", "fr": "fre", "es": "spa", "it": "ita",
	"pl": "pol", "hu": "hun", "ru": "rus", "ja": "jpn", "pt": "por",
}

// mp4Language vrátí jazyk pro metadata MP4 (ISO 639-2) nebo "und".
func mp4Language(lang *string) string {
	l := strings.ToLower(strings.TrimSpace(deref(lang)))
	if len(l) == 3 {
		return l
	}
	if v, ok := iso6392[scanner.NormalizeLanguage(l)]; ok {
		return v
	}
	return "und"
}

// Command sestaví argumenty ffmpeg pro převod podle plánu. Výsledek jde do
// WorkDir/out.mp4; postup se hlásí na stdout (-progress).
func Command(plan Plan, p Profile, mf model.MediaFile, in Inputs) []string {
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}
	// AVI (Xvid) mívá nespojité časové značky – doplní je demuxer.
	if deref(mf.Container) == "avi" {
		args = append(args, "-fflags", "+genpts")
	}
	// Vstupy jsou vždy místní soubory; playlist v knihovně nesmí ffmpeg
	// poslat na síť.
	args = append(args, "-protocol_whitelist", "file", "-i", in.Source)
	extInput := map[uuid.UUID]int{}
	for _, s := range plan.Subtitles {
		if s.External == nil || s.Op != "mov_text" {
			continue
		}
		path, ok := in.External[*s.External]
		if !ok {
			continue
		}
		extInput[*s.External] = len(extInput) + 1
		args = append(args, "-protocol_whitelist", "file", "-i", path)
	}

	// ---- obraz ----
	args = append(args, "-map", "0:"+strconv.Itoa(plan.Video.Source))
	if plan.Video.Op == OpEncode {
		var vf []string
		if plan.Video.Deinterlace {
			vf = append(vf, "bwdif=mode=send_frame")
		}
		// Čtvercové pixely (anamorfní zdroj) a rámeček podle plánu; plán už
		// počítá s otočením, které ffmpeg při dekódování použije sám.
		if t := plan.Video.ToneMap; t != "" {
			// HDR → SDR: zmenšit (ještě v PQ/HLG), převést do lineárního
			// světla, tone mapping (hable) v BT.709, zpět na BT.709 limited.
			// Barevné údaje zdroje se zadají výslovně – soubory je často
			// nemají u snímků vyplněné.
			vf = append(vf,
				fmt.Sprintf("zscale=w=%d:h=%d:f=lanczos:tin=%s:min=2020_ncl:pin=2020:rin=limited:t=linear:npl=100",
					plan.Video.Width, plan.Video.Height, t),
				"format=gbrpf32le", "zscale=p=709", "tonemap=tonemap=hable:desat=0",
				"zscale=t=709:m=709:r=limited", "setsar=1", "format=yuv420p")
		} else {
			vf = append(vf, fmt.Sprintf("scale=%d:%d:flags=lanczos", plan.Video.Width, plan.Video.Height), "setsar=1",
				"format=yuv420p")
		}
		args = append(args, "-c:v", "libx264", "-preset", p.Preset, "-crf", strconv.Itoa(p.CRF),
			"-profile:v", "high", "-pix_fmt", "yuv420p", "-vf", strings.Join(vf, ","))
		if plan.Video.ToneMap != "" {
			args = append(args, "-color_primaries", "bt709", "-color_trc", "bt709", "-colorspace", "bt709")
		}
	} else {
		args = append(args, "-c:v", "copy")
	}

	// ---- zvuk ----
	for i, a := range plan.Audio {
		n := strconv.Itoa(i)
		args = append(args, "-map", "0:"+strconv.Itoa(a.Source))
		switch a.Op {
		case OpAAC:
			br := a.Bitrate
			if br <= 0 {
				br = p.StereoBitrate
			}
			args = append(args, "-c:a:"+n, "aac", "-b:a:"+n, strconv.Itoa(br)+"k", "-ac:a:"+n, strconv.Itoa(max(a.Channels, 1)))
		case OpAC3:
			br := a.Bitrate
			if br <= 0 {
				br = 640
			}
			args = append(args, "-c:a:"+n, "ac3", "-b:a:"+n, strconv.Itoa(br)+"k", "-ac:a:"+n, strconv.Itoa(min(max(a.Channels, 1), 6)))
		default:
			args = append(args, "-c:a:"+n, "copy")
		}
		args = append(args, "-metadata:s:a:"+n, "language="+mp4Language(a.Language),
			"-metadata:s:a:"+n, "title="+deref(a.Title))
		var disp []string
		if a.Default {
			disp = append(disp, "default")
		}
		if a.Comment {
			disp = append(disp, "comment")
		}
		if a.VisualI {
			disp = append(disp, "visual_impaired")
		}
		args = append(args, "-disposition:a:"+n, dispositions(disp))
	}

	// ---- titulky ----
	si := 0
	for _, s := range plan.Subtitles {
		if s.Op != "mov_text" {
			continue
		}
		switch {
		case s.Source != nil:
			args = append(args, "-map", "0:"+strconv.Itoa(*s.Source))
		case s.External != nil:
			k, ok := extInput[*s.External]
			if !ok {
				continue
			}
			args = append(args, "-map", strconv.Itoa(k)+":0")
		default:
			continue
		}
		n := strconv.Itoa(si)
		args = append(args, "-c:s:"+n, "mov_text", "-metadata:s:s:"+n, "language="+mp4Language(s.Language),
			"-metadata:s:s:"+n, "title="+deref(s.Title))
		var disp []string
		if s.Default {
			disp = append(disp, "default")
		}
		if s.Forced {
			disp = append(disp, "forced")
		}
		args = append(args, "-disposition:s:"+n, dispositions(disp))
		si++
	}

	// HEVC v MP4 hraje Apple jen se značkou hvc1.
	if plan.Video.Op != OpEncode && deref(mf.VideoCodec) == "hevc" {
		args = append(args, "-tag:v", "hvc1")
	}
	if in.Threads > 0 {
		args = append(args, "-threads", strconv.Itoa(in.Threads))
	}
	args = append(args, "-map_metadata", "0", "-map_chapters", "0",
		"-movflags", "+faststart", "-max_muxing_queue_size", "4096",
		"-progress", "pipe:1", "-nostats",
		"-f", "mp4", filepath.Join(in.WorkDir, OutputName))
	return args
}

func dispositions(d []string) string {
	if len(d) == 0 {
		return "0"
	}
	return strings.Join(d, "+")
}

// ExtractCommand sestaví příkaz, který vyjme vloženou stopu idx do souboru
// WorkDir/ExtractName: ASS/SSA jako ASS, PGS beze změny jako .sup.
func ExtractCommand(source string, idx int, op, workDir string) []string {
	codec, format := "ass", "ass"
	if op == OpExtractSup {
		codec, format = "copy", "sup"
	}
	return []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-protocol_whitelist", "file", "-i", source,
		"-map", "0:" + strconv.Itoa(idx), "-c:s", codec, "-f", format, filepath.Join(workDir, ExtractName(idx, op))}
}

// MeasureCommand přečte celý zdroj bez převodu (kopie do null), aby
// -progress ukázal jeho skutečnou délku. Hlavička (hlavně u AVI) může mít
// délku špatně, viz MeasuredDuration.
func MeasureCommand(source string) []string {
	return []string{"-nostdin", "-hide_banner", "-loglevel", "error",
		"-protocol_whitelist", "file", "-i", source,
		"-map", "0:v?", "-map", "0:a?", "-c", "copy",
		"-progress", "pipe:1", "-nostats", "-f", "null", "-"}
}

// Extracted vrátí titulky, které plán vyjímá vedle videa (pro výměnu).
func Extracted(plan Plan, workDir string) []scanner.ExtractedSub {
	var out []scanner.ExtractedSub
	for _, s := range plan.Subtitles {
		if !extracts(s.Op) || s.Source == nil {
			continue
		}
		out = append(out, scanner.ExtractedSub{
			File:     filepath.Join(workDir, ExtractName(*s.Source, s.Op)),
			Language: scanner.NormalizeLanguage(deref(s.Language)),
			Forced:   s.Forced,
		})
	}
	return out
}
