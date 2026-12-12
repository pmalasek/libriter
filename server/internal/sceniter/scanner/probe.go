package scanner

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/storage"
)

// probeTimeout je strop na jeden běh ffprobe (soubor na pomalém síťovém disku).
const probeTimeout = 2 * time.Minute

type ffprobeOutput struct {
	Streams []struct {
		Index      int    `json:"index"`
		CodecType  string `json:"codec_type"`
		CodecName  string `json:"codec_name"`
		Profile    string `json:"profile"`
		Width      int    `json:"width"`
		Height     int    `json:"height"`
		PixFmt     string `json:"pix_fmt"`
		Channels   int    `json:"channels"`
		Layout     string `json:"channel_layout"`
		SAR        string `json:"sample_aspect_ratio"`
		Transfer   string `json:"color_transfer"`
		FrameRate  string `json:"avg_frame_rate"`
		RFrameRate string `json:"r_frame_rate"`
		FieldOrder string `json:"field_order"`
		SideData   []struct {
			Type     string  `json:"side_data_type"`
			Rotation float64 `json:"rotation"`
		} `json:"side_data_list"`
		Tags        map[string]string `json:"tags"`
		Disposition map[string]int    `json:"disposition"`
	} `json:"streams"`
	Format struct {
		FormatName string            `json:"format_name"`
		Duration   string            `json:"duration"`
		BitRate    string            `json:"bit_rate"`
		Tags       map[string]string `json:"tags"`
	} `json:"format"`
}

// Probe zjistí kontejner, délku a stopy souboru přes ffprobe. Selhání se
// vrací jako Probe.Error – soubor se přesto založí (třeba jde přehrát).
func Probe(ctx context.Context, ffprobe, path string) *storage.Probe {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, ffprobe, "-v", "error", "-print_format", "json",
		"-show_format", "-show_streams",
		// Jen místní soubor: playlist nebo .concat v knihovně by jinak
		// ffprobe poslal na síť nebo k jiným souborům.
		"-protocol_whitelist", "file", path)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return &storage.Probe{Error: truncate(msg, 500)}
	}
	return parseProbe(stdout.Bytes())
}

func parseProbe(data []byte) *storage.Probe {
	var out ffprobeOutput
	if err := json.Unmarshal(data, &out); err != nil {
		return &storage.Probe{Error: fmt.Sprintf("výstup ffprobe: %v", err)}
	}
	p := &storage.Probe{Container: containerName(out.Format.FormatName), Title: formatTitle(out.Format.Tags)}
	p.DurationSec, _ = strconv.ParseFloat(out.Format.Duration, 64)
	p.Bitrate, _ = strconv.ParseInt(out.Format.BitRate, 10, 64)

	for _, s := range out.Streams {
		kind := s.CodecType
		if kind != "video" && kind != "audio" && kind != "subtitle" {
			continue
		}
		// Obrázek přiložený k souboru (plakát v MKV) není stopa videa.
		if kind == "video" && s.Disposition["attached_pic"] == 1 {
			continue
		}
		st := model.Stream{
			Index:     s.Index,
			Kind:      kind,
			Codec:     strPtr(s.CodecName),
			Title:     strPtr(s.Tags["title"]),
			IsDefault: s.Disposition["default"] == 1,
			IsForced:  s.Disposition["forced"] == 1 || strings.EqualFold(strings.TrimSpace(s.Tags["title"]), "forced"),
		}
		if lang := NormalizeLanguage(s.Tags["language"]); lang != "" {
			st.Language = &lang
		} else if raw := strings.TrimSpace(s.Tags["language"]); raw != "" && raw != "und" {
			st.Language = &raw
		}
		if kind == "audio" && s.Channels > 0 {
			ch := s.Channels
			st.Channels = &ch
		}
		if kind == "audio" {
			st.Profile, st.ChannelLayout = strPtr(s.Profile), strPtr(s.Layout)
			st.IsComment = s.Disposition["comment"] == 1
			st.IsVisualImpaired = s.Disposition["visual_impaired"] == 1
		}
		if kind == "video" && p.VideoCodec == "" {
			p.VideoCodec, p.VideoProfile = s.CodecName, s.Profile
			p.Width, p.Height, p.PixFmt = s.Width, s.Height, s.PixFmt
			if s.SAR != "" && s.SAR != "0:1" && s.SAR != "N/A" {
				p.SampleAspect = s.SAR
			}
			p.ColorTransfer = s.Transfer
			p.FrameRate = frameRate(s.FrameRate, s.RFrameRate)
			if s.FieldOrder != "unknown" {
				p.FieldOrder = s.FieldOrder
			}
			p.Rotation = rotation(s.Tags["rotate"])
			for _, sd := range s.SideData {
				if sd.Type == "Display Matrix" && sd.Rotation != 0 {
					p.Rotation = int(sd.Rotation)
				}
			}
		}
		p.Streams = append(p.Streams, st)
	}
	return p
}

// formatTitle vrátí tag title kontejneru (klíč bývá i velkými písmeny).
func formatTitle(tags map[string]string) string {
	for k, v := range tags {
		if strings.EqualFold(k, "title") {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// ProbeTitle zjistí jen název vložený v souboru – rychlé, čte hlavičku.
// Doplňuje název u souborů prozkoumaných před zavedením embedded_title.
func ProbeTitle(ctx context.Context, ffprobe, path string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-print_format", "json",
		"-show_entries", "format_tags", "-protocol_whitelist", "file", path).Output()
	if err != nil {
		return "", err
	}
	var res ffprobeOutput
	if err := json.Unmarshal(out, &res); err != nil {
		return "", err
	}
	return formatTitle(res.Format.Tags), nil
}

// containerName převede format_name z ffprobe ("matroska,webm",
// "mov,mp4,m4a,3gp,3g2,mj2") na jedno jméno, se kterým počítá rozhodování
// o přehrávání.
func containerName(format string) string {
	switch {
	case strings.HasPrefix(format, "matroska"):
		return "matroska"
	case strings.HasPrefix(format, "mov,mp4"):
		return "mp4"
	case format == "":
		return ""
	}
	name, _, _ := strings.Cut(format, ",")
	return name
}

func strPtr(s string) *string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	return &s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// frameRate vrátí průměrnou snímkovou frekvenci („25/1“), jinak základní.
func frameRate(avg, base string) string {
	for _, v := range []string{avg, base} {
		if v != "" && v != "0/0" && v != "N/A" {
			return v
		}
	}
	return ""
}

// rotation přečte tag rotate (starší MP4 z telefonů).
func rotation(tag string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(tag))
	return n
}
