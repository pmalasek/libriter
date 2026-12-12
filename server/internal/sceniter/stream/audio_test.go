package stream

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"mediater/internal/sceniter/model"
)

type track struct {
	codec   string
	ch      int
	lang    string
	def     bool
	comment bool
}

func withAudio(container, video string, tracks ...track) model.MediaFile {
	mf := model.MediaFile{FilePath: "Filmy/x." + container, Container: s(container), VideoCodec: s(video), PixFmt: s("yuv420p")}
	mf.Streams = append(mf.Streams, model.Stream{Index: 0, Kind: "video", Codec: s(video)})
	for i, tr := range tracks {
		ch := tr.ch
		st := model.Stream{Index: i + 1, Kind: "audio", Codec: s(tr.codec), Channels: &ch, IsDefault: tr.def,
			IsComment: tr.comment}
		if tr.lang != "" {
			st.Language = s(tr.lang)
		}
		mf.Streams = append(mf.Streams, st)
	}
	return mf
}

func TestChooseAudio(t *testing.T) {
	web, tvos, androidtv := ProfileFor("web"), ProfileFor("tvos"), ProfileFor("androidtv")
	surround := WithSurround(androidtv)
	stereoCs, surroundCs := track{codec: "aac", ch: 2, lang: "cze", def: true}, track{codec: "ac3", ch: 6, lang: "cze"}

	cases := []struct {
		name   string
		tracks []track
		p      Profile
		lang   string
		want   int
	}{
		{"web: stereo před 5.1", []track{surroundCs, {codec: "aac", ch: 2, lang: "cze"}}, web, "", 2},
		{"Apple TV: 5.1 stejného jazyka", []track{stereoCs, surroundCs}, tvos, "", 2},
		{"Google TV bez 5.1: stereo", []track{stereoCs, surroundCs}, androidtv, "", 1},
		{"Google TV s 5.1: AC3", []track{stereoCs, surroundCs}, surround, "", 2},
		{"vynutit stereo na Apple TV", []track{stereoCs, surroundCs}, Stereo(tvos), "", 1},
		{"jazyk má přednost před kanály", []track{stereoCs, {codec: "ac3", ch: 6, lang: "eng"}}, tvos, "", 1},
		{"preferovaný jazyk (jiný zápis kódu)", []track{stereoCs, {codec: "aac", ch: 2, lang: "eng"}}, web, "en", 2},
		{"neznámý preferovaný jazyk → výchozí stopa", []track{{codec: "aac", ch: 2, lang: "eng"}, stereoCs}, web, "ja", 2},
		{"komentář se nevybere", []track{{codec: "ac3", ch: 6, lang: "cze", comment: true}, stereoCs}, tvos, "", 2},
		{"jen komentář → vybere se", []track{{codec: "aac", ch: 2, lang: "cze", comment: true}}, web, "", 1},
		{"podporovaný kodek před vícekanálovým", []track{{codec: "dts", ch: 6, lang: "cze", def: true}, {codec: "aac", ch: 2, lang: "cze"}}, tvos, "", 2},
		{"bez jazyka", []track{{codec: "aac", ch: 2, def: true}, {codec: "ac3", ch: 6}}, tvos, "", 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := DecideAudio(withAudio("mp4", "h264", c.tracks...), c.p, AudioChoice{Language: c.lang})
			if d.AudioIndex == nil || *d.AudioIndex != c.want {
				t.Fatalf("stopa %v, chci %d", d.AudioIndex, c.want)
			}
		})
	}

	// Ruční volba platí i pro komentář.
	idx := 1
	d := DecideAudio(withAudio("mp4", "h264", track{codec: "aac", ch: 2, comment: true}, stereoCs), web, AudioChoice{Index: &idx})
	if *d.AudioIndex != 1 {
		t.Fatalf("ruční volba: %d", *d.AudioIndex)
	}
}

func TestDeliveredAudio(t *testing.T) {
	tvos, androidtv := ProfileFor("tvos"), ProfileFor("androidtv")
	surround := WithSurround(androidtv)

	cases := []struct {
		name  string
		mf    model.MediaFile
		p     Profile
		mode  string
		out   string // codec/kanály
		codec string // AudioCodec pro HLS
	}{
		{"DTS 5.1 na Google TV s 5.1 → AC3 5.1", withAudio("matroska", "h264", track{codec: "dts", ch: 6, def: true}),
			surround, ModeTranscodeAudio, "ac3/6", AudioAC3},
		{"DTS 5.1 na Google TV bez 5.1 → AAC stereo", withAudio("matroska", "h264", track{codec: "dts", ch: 6, def: true}),
			androidtv, ModeTranscodeAudio, "aac/2", AudioAAC},
		{"DTS 7.1 → AC3 5.1", withAudio("matroska", "h264", track{codec: "dts", ch: 8, def: true}),
			surround, ModeTranscodeAudio, "ac3/6", AudioAC3},
		{"převod obrazu kopíruje AC3 5.1 pro Apple TV", withAudio("avi", "mpeg4", track{codec: "ac3", ch: 6, def: true}),
			tvos, ModeTranscode, "ac3/6", AudioCopy},
		{"převod obrazu kopíruje AAC stereo", withAudio("avi", "mpeg4", track{codec: "aac", ch: 2, def: true}),
			ProfileFor("web"), ModeTranscode, "aac/2", AudioCopy},
		{"převod obrazu, AAC 5.1 pro web → stereo", withAudio("avi", "mpeg4", track{codec: "aac", ch: 6, def: true}),
			ProfileFor("web"), ModeTranscode, "aac/2", AudioAAC},
		{"převod obrazu, MP2 pro Apple TV → AAC stereo", withAudio("avi", "mpeg2video", track{codec: "mp2", ch: 2, def: true}),
			tvos, ModeTranscode, "aac/2", AudioAAC},
		{"přebalení nemění zvuk", withAudio("matroska", "h264", track{codec: "ac3", ch: 6, def: true}),
			tvos, ModeRemux, "ac3/6", AudioCopy},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := Decide(c.mf, c.p, nil)
			if d.Mode != c.mode {
				t.Fatalf("režim %s, chci %s", d.Mode, c.mode)
			}
			if got := d.AudioOut.Codec + "/" + strconv.Itoa(d.AudioOut.Channels); got != c.out {
				t.Fatalf("doručený zvuk %s, chci %s", got, c.out)
			}
			if got := d.AudioCodec(); got != c.codec {
				t.Fatalf("výstup HLS %s, chci %s", got, c.codec)
			}
		})
	}
}

func TestAudioArgsAndSessionKey(t *testing.T) {
	eight := 8
	o := Options{UserID: uuid.New(), MediaID: uuid.New(), Path: "/x.mkv", Mode: ModeTranscodeAudio, AudioCodec: AudioAC3,
		Source: SourceInfo{Audio: &model.Stream{Index: 1, Kind: "audio", Channels: &eight}}}
	args := strings.Join(ffmpegArgs(o, "/tmp/hls", 0, 0), " ")
	if !strings.Contains(args, "-c:a ac3 -b:a 640k -ac 6") {
		t.Fatalf("AC3 z 7.1: %s", args)
	}
	o.Mode, o.AudioCodec = ModeTranscode, AudioCopy
	if args := ffmpegArgs(o, "/tmp/hls", 0, 0); !slices.Contains(args, "libx264") || !strings.Contains(strings.Join(args, " "), "-c:a copy") {
		t.Fatalf("převod obrazu s kopií zvuku: %v", args)
	}
	o.AudioCodec = ""
	if args := strings.Join(ffmpegArgs(o, "/tmp/hls", 0, 0), " "); !strings.Contains(args, "-c:a aac -ac 2") {
		t.Fatalf("výchozí zvuk převodu: %s", args)
	}

	base := o
	other := o
	other.AudioCodec = AudioAC3
	if sessionKey(base) == sessionKey(other) {
		t.Fatal("klíč převodu nerozlišuje výstup zvuku")
	}
	other = o
	other.Version = "123@456"
	if sessionKey(base) == sessionKey(other) {
		t.Fatal("klíč převodu nerozlišuje verzi souboru")
	}
}
