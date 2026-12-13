package optimize

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"mediater/internal/sceniter/model"
)

func sp(s string) *string { return &s }
func ip(n int) *int       { return &n }

type src struct {
	container, codec, pix, sar, transfer, field string
	w, h                                        int
	streams                                     []model.Stream
	external                                    []model.ExternalSubtitle
}

func audio(idx int, codec string, ch int, lang string, def bool) model.Stream {
	s := model.Stream{Index: idx, Kind: "audio", Codec: sp(codec), Channels: ip(ch), IsDefault: def}
	if lang != "" {
		s.Language = sp(lang)
	}
	return s
}

func sub(idx int, codec, lang string) model.Stream {
	return model.Stream{Index: idx, Kind: "subtitle", Codec: sp(codec), Language: sp(lang)}
}

func file(s src) model.MediaFile {
	pix := s.pix
	if pix == "" {
		pix = "yuv420p"
	}
	d := 3600.0
	mf := model.MediaFile{ID: uuid.New(), FilePath: "Filmy/x." + s.container, Container: sp(s.container),
		VideoCodec: sp(s.codec), PixFmt: sp(pix), Width: ip(s.w), Height: ip(s.h), DurationSec: &d, ProbeVersion: 2,
		Subtitles: s.external}
	if mf.Subtitles == nil {
		mf.Subtitles = []model.ExternalSubtitle{}
	}
	if s.sar != "" {
		mf.SampleAspect = sp(s.sar)
	}
	if s.transfer != "" {
		mf.ColorTransfer = sp(s.transfer)
	}
	if s.field != "" {
		mf.FieldOrder = sp(s.field)
	}
	mf.Streams = append([]model.Stream{{Index: 0, Kind: "video", Codec: sp(s.codec)}}, s.streams...)
	return mf
}

func TestAnalyze(t *testing.T) {
	movie, episode := DefaultProfile(model.KindMovie), DefaultProfile(model.KindEpisode)
	compat := movie
	compat.Goal = GoalCompat
	aac := []model.Stream{audio(1, "aac", 2, "cs", true)}

	cases := []struct {
		name     string
		mf       model.MediaFile
		profile  Profile
		action   Action
		priority Priority
		reasons  []string
		video    string
		w, h     int
		audio    []string // codec/kanály/op výstupních stop
	}{
		{name: "MP4 H.264 AAC v cílové velikosti", mf: file(src{container: "mp4", codec: "h264", w: 1280, h: 720, streams: aac}),
			profile: movie, action: ActionNone},
		{name: "MKV, kompatibilní stopy → přebalit", mf: file(src{container: "matroska", codec: "h264", w: 1280, h: 720, streams: aac}),
			profile: movie, action: ActionConvert, priority: PriorityRemux, reasons: []string{ReasonContainer},
			video: OpCopy, w: 1280, h: 720, audio: []string{"aac/2/copy"}},
		{name: "H.264 jen s AC3 5.1 → doplnit AAC stereo",
			mf:      file(src{container: "mp4", codec: "h264", w: 1280, h: 720, streams: []model.Stream{audio(1, "ac3", 6, "cs", true)}}),
			profile: movie, action: ActionConvert, priority: PriorityAudio, reasons: []string{ReasonMissingStereo},
			video: OpCopy, w: 1280, h: 720, audio: []string{"aac/2/aac", "ac3/6/copy"}},
		{name: "HEVC v cílové velikosti → volitelné",
			mf:      file(src{container: "mp4", codec: "hevc", w: 1280, h: 720, streams: aac}),
			profile: movie, action: ActionOptional, priority: PriorityTranscode, reasons: []string{ReasonHEVC},
			video: OpEncode, w: 1280, h: 720, audio: []string{"aac/2/copy"}},
		{name: "Xvid AVI s AC3 stereo",
			mf:      file(src{container: "avi", codec: "mpeg4", w: 640, h: 272, streams: []model.Stream{audio(1, "ac3", 2, "cs", false)}}),
			profile: movie, action: ActionConvert, priority: PriorityTranscode, reasons: []string{ReasonVideoCodec, ReasonContainer, ReasonMissingStereo},
			video: OpEncode, w: 640, h: 272, audio: []string{"aac/2/aac", "ac3/2/copy"}},
		{name: "1080p film → 720p", mf: file(src{container: "mp4", codec: "h264", w: 1920, h: 1080, streams: aac}),
			profile: movie, action: ActionConvert, priority: PrioritySpace, reasons: []string{ReasonTooLarge},
			video: OpEncode, w: 1280, h: 720, audio: []string{"aac/2/copy"}},
		{name: "1080p a cíl jen kompatibilita → nic", mf: file(src{container: "mp4", codec: "h264", w: 1920, h: 1080, streams: aac}),
			profile: compat, action: ActionNone},
		{name: "díl 4:3 PAL anamorfní → 480×360",
			mf:      file(src{container: "matroska", codec: "mpeg2video", w: 720, h: 576, sar: "16:15", field: "tt", streams: aac}),
			profile: episode, action: ActionConvert, priority: PriorityTranscode, reasons: []string{ReasonVideoCodec, ReasonTooLarge, ReasonContainer},
			video: OpEncode, w: 480, h: 360, audio: []string{"aac/2/copy"}},
		{name: "díl 320×240 se nezvětšuje", mf: file(src{container: "avi", codec: "mpeg4", w: 320, h: 240, streams: aac}),
			profile: episode, action: ActionConvert, priority: PriorityTranscode, video: OpEncode, w: 320, h: 240,
			reasons: []string{ReasonVideoCodec, ReasonContainer}, audio: []string{"aac/2/copy"}},
		{name: "film 2,39:1 se vejde na šířku", mf: file(src{container: "mp4", codec: "h264", w: 1920, h: 800, streams: aac}),
			profile: movie, action: ActionConvert, priority: PrioritySpace, reasons: []string{ReasonTooLarge},
			video: OpEncode, w: 1280, h: 534, audio: []string{"aac/2/copy"}},
		{name: "DTS 5.1 → AC3 5.1 a AAC stereo",
			mf:      file(src{container: "matroska", codec: "h264", w: 1280, h: 720, streams: []model.Stream{audio(1, "dts", 6, "cs", true)}}),
			profile: movie, action: ActionConvert, priority: PriorityAudio,
			reasons: []string{ReasonContainer, ReasonAudioCodec, ReasonDTS, ReasonMissingStereo},
			video:   OpCopy, w: 1280, h: 720, audio: []string{"aac/2/aac", "ac3/6/ac3"}},
		{name: "HDR 4K → SDR 720p (tone mapping)", mf: file(src{container: "matroska", codec: "hevc", pix: "yuv420p10le", transfer: "smpte2084", w: 3840, h: 2160, streams: aac}),
			profile: movie, action: ActionConvert, priority: PriorityTranscode,
			reasons: []string{ReasonTooLarge, ReasonHDR, ReasonContainer},
			video:   OpEncode, w: 1280, h: 720, audio: []string{"aac/2/copy"}},
		{name: "PGS titulky → ruční kontrola", mf: file(src{container: "matroska", codec: "h264", w: 1280, h: 720,
			streams: []model.Stream{audio(1, "aac", 2, "cs", true), sub(2, "hdmv_pgs_subtitle", "cs")}}),
			profile: movie, action: ActionReview, priority: PriorityRemux},
		{name: "7.1 → ruční kontrola", mf: file(src{container: "matroska", codec: "h264", w: 1280, h: 720,
			streams: []model.Stream{audio(1, "eac3", 8, "cs", true)}}),
			profile: movie, action: ActionReview, priority: PriorityAudio},
		{name: "AC3 5.1 první, AAC stereo druhá → přeřadit",
			mf: file(src{container: "mp4", codec: "h264", w: 1280, h: 720,
				streams: []model.Stream{audio(1, "ac3", 6, "cs", true), audio(2, "aac", 2, "cs", false)}}),
			// Web dnes vybere stereo, které není první → přebalení.
			profile: movie, action: ActionConvert, priority: PriorityRemux, reasons: []string{ReasonAudioOrder},
			video: OpCopy, w: 1280, h: 720, audio: []string{"aac/2/copy", "ac3/6/copy"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			plan := Analyze(c.mf, c.profile, "cs")
			if plan.Action != c.action || plan.Priority != c.priority {
				t.Fatalf("akce %s/%s, chci %s/%s; důvody %v", plan.Action, plan.Priority, c.action, c.priority, plan.Reasons)
			}
			for _, r := range c.reasons {
				if !slices.Contains(plan.Reasons, r) {
					t.Fatalf("chybí důvod %s v %v", r, plan.Reasons)
				}
			}
			if c.action != ActionConvert && c.action != ActionOptional {
				return
			}
			if plan.Video.Op != c.video || plan.Video.Width != c.w || plan.Video.Height != c.h {
				t.Fatalf("obraz %+v, chci %s %d×%d", plan.Video, c.video, c.w, c.h)
			}
			var got []string
			for _, a := range plan.Audio {
				got = append(got, a.Codec+"/"+itoa(a.Channels)+"/"+a.Op)
			}
			if !slices.Equal(got, c.audio) {
				t.Fatalf("zvuk %v, chci %v", got, c.audio)
			}
			if !plan.Audio[0].Default {
				t.Fatal("první stopa není výchozí")
			}
			surround := slices.ContainsFunc(plan.Audio, func(a AudioPlan) bool { return a.Channels > 2 })
			for k, m := range plan.After {
				// Klient s 5.1 hraje druhou (vícekanálovou) stopu; přehrávač ji
				// v souboru vybrat neumí, dostane ji přebalením.
				if m == "remux" && surround && (k == "tvos" || k == "androidtv_surround") {
					continue
				}
				if m != "direct" && !(k == "web" && plan.Video.Op == OpCopy && *c.mf.VideoCodec == "hevc") {
					t.Fatalf("po převodu %s hraje %s", k, m)
				}
			}
			// Druhá analýza výsledku nic nenavrhne a stopy nepřidá.
			again := Analyze(Output(c.mf, plan), c.profile, "cs")
			if again.Action != ActionNone {
				t.Fatalf("druhá analýza: %s %v", again.Action, again.Reasons)
			}
		})
	}
}

func TestAnalyzeLanguagesAndComments(t *testing.T) {
	comment := audio(3, "aac", 2, "cs", false)
	comment.IsComment = true
	mf := file(src{container: "matroska", codec: "h264", w: 1280, h: 720, streams: []model.Stream{
		audio(1, "dts", 6, "en", false), audio(2, "ac3", 6, "cs", true), comment,
		sub(4, "subrip", "cs"), sub(5, "ass", "en"),
	}, external: []model.ExternalSubtitle{
		{ID: uuid.New(), FilePath: "Filmy/x.en.srt", Language: sp("en"), Format: "srt"},
		{ID: uuid.New(), FilePath: "Filmy/x.cs.ass", Language: sp("cs"), Format: "ass"},
	}})
	plan := Analyze(mf, DefaultProfile(model.KindMovie), "cs")
	var got []string
	for _, a := range plan.Audio {
		got = append(got, deref(a.Language)+":"+a.Codec+"/"+itoa(a.Channels)+"/"+itoa(a.Source))
	}
	// Výchozí jazyk (čeština) první, stereo před 5.1, komentář na konci.
	want := []string{"cs:aac/2/2", "cs:ac3/6/2", "en:aac/2/1", "en:ac3/6/1", "cs:aac/2/3"}
	if !slices.Equal(got, want) {
		t.Fatalf("zvuk %v, chci %v", got, want)
	}
	if !plan.Audio[4].Comment || plan.Audio[4].Default {
		t.Fatalf("komentář %+v", plan.Audio[4])
	}
	var ops []string
	for _, s := range plan.Subtitles {
		ops = append(ops, s.Op+":"+deref(s.Language))
	}
	if !slices.Equal(ops, []string{"mov_text:cs", "extract:en", "mov_text:en"}) {
		t.Fatalf("titulky %v", ops)
	}
	if !slices.Contains(plan.Reasons, ReasonEmbedSubs) || !slices.Contains(plan.Lossy, "dts") {
		t.Fatalf("důvody %v, ztráty %v", plan.Reasons, plan.Lossy)
	}
	out := Output(mf, plan)
	if len(out.Subtitles) != 1 || out.Subtitles[0].Format != "ass" {
		t.Fatalf("externí titulky po převodu %+v", out.Subtitles)
	}
	if again := Analyze(out, DefaultProfile(model.KindMovie), "cs"); again.Action != ActionNone {
		t.Fatalf("druhá analýza: %s %v", again.Action, again.Reasons)
	}
}

func TestAnalyzeWithoutProbe(t *testing.T) {
	mf := model.MediaFile{FilePath: "Filmy/x.avi", Streams: []model.Stream{}, Subtitles: []model.ExternalSubtitle{}}
	if plan := Analyze(mf, DefaultProfile(model.KindMovie), "cs"); plan.Action != ActionReview || plan.Reasons[0] != ReasonNoProbe {
		t.Fatalf("%+v", plan)
	}
	old := file(src{container: "matroska", codec: "h264", w: 1280, h: 720, streams: []model.Stream{audio(1, "aac", 2, "cs", true)}})
	old.ProbeVersion = 1
	if plan := Analyze(old, DefaultProfile(model.KindMovie), "cs"); !plan.Incomplete || !slices.Contains(plan.Reasons, ReasonIncomplete) {
		t.Fatalf("neúplné údaje %+v", plan)
	}
}

func TestFitBox(t *testing.T) {
	for _, c := range []struct{ w, h, mw, mh, ow, oh int }{
		{1920, 1080, 1280, 720, 1280, 720},
		{1920, 1080, 640, 360, 640, 360},
		{640, 480, 640, 360, 480, 360},
		{320, 240, 640, 360, 320, 240},
		{1024, 576, 1280, 720, 1024, 576},
		{1080, 1920, 1280, 720, 406, 720},
	} {
		if w, h := fitBox(c.w, c.h, c.mw, c.mh); w != c.ow || h != c.oh {
			t.Errorf("%d×%d do %d×%d = %d×%d, chci %d×%d", c.w, c.h, c.mw, c.mh, w, h, c.ow, c.oh)
		}
	}
}

func itoa(n int) string {
	if n < 0 {
		return "-" + itoa(-n)
	}
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// „Převést i tak“: se souhlasem se ztrátou jdou obrázkové titulky a zvuk nad
// 5.1 převést; výsledek už nic nenavrhne. Bez souhlasu zůstává ruční
// kontrola, soubor bez údajů ji má vždy.
func TestAnalyzeAcceptLoss(t *testing.T) {
	movie := DefaultProfile(model.KindMovie)
	accept := Options{AcceptLoss: true}
	cases := []struct {
		name      string
		mf        model.MediaFile
		lossy     []string
		reasons   []string
		subs      []string // op titulků v plánu
		audio     []string
		subsAfter int // vložených titulků ve výsledku
	}{
		{name: "Titanic: 10bit H.264, PGS i SRT",
			mf: file(src{container: "matroska", codec: "h264", pix: "yuv420p10le", w: 1280, h: 720, streams: []model.Stream{
				audio(1, "ac3", 2, "cs", true), audio(2, "ac3", 6, "en", false),
				sub(3, "hdmv_pgs_subtitle", "cs"), sub(4, "subrip", "cs"), sub(5, "hdmv_pgs_subtitle", "en")}}),
			lossy: []string{"video"}, reasons: []string{ReasonImageSubs, ReasonExtractSup, ReasonVideoCodec},
			subs: []string{OpExtractSup, "mov_text", OpExtractSup}, audio: []string{"aac/2/aac", "ac3/2/copy", "aac/2/aac", "ac3/6/copy"}, subsAfter: 1},
		{name: "VobSub se zahodí",
			mf: file(src{container: "matroska", codec: "h264", w: 1280, h: 720, streams: []model.Stream{
				audio(1, "aac", 2, "cs", true), sub(2, "dvd_subtitle", "cs")}}),
			lossy: []string{LossImageSubs}, reasons: []string{ReasonImageSubs, ReasonContainer},
			subs: []string{}, audio: []string{"aac/2/copy"}},
		{name: "TrueHD 7.1 → AC3 5.1 a AAC stereo",
			mf: file(src{container: "matroska", codec: "h264", w: 1280, h: 720, streams: []model.Stream{
				audio(1, "truehd", 8, "cs", true)}}),
			lossy: []string{LossSurround}, reasons: []string{ReasonSurround71},
			subs: []string{}, audio: []string{"aac/2/aac", "ac3/6/ac3"}},
		{name: "E-AC3 7.1 se také převede na 5.1",
			mf: file(src{container: "matroska", codec: "h264", w: 1280, h: 720, streams: []model.Stream{
				audio(1, "eac3", 8, "cs", true)}}),
			lossy: []string{LossSurround}, reasons: []string{ReasonSurround71},
			subs: []string{}, audio: []string{"aac/2/aac", "ac3/6/ac3"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if plan := Analyze(c.mf, movie, "cs"); plan.Action != ActionReview {
				t.Fatalf("bez souhlasu %s, čekám ruční kontrolu", plan.Action)
			}
			plan := AnalyzeWith(c.mf, movie, "cs", accept)
			if plan.Action != ActionConvert {
				t.Fatalf("akce %s %v", plan.Action, plan.Reasons)
			}
			for _, r := range c.reasons {
				if !slices.Contains(plan.Reasons, r) {
					t.Fatalf("chybí důvod %s v %v", r, plan.Reasons)
				}
			}
			if !slices.Equal(plan.Lossy, c.lossy) {
				t.Fatalf("ztráty %v, chci %v", plan.Lossy, c.lossy)
			}
			subs := []string{}
			for _, s := range plan.Subtitles {
				subs = append(subs, s.Op)
			}
			if !slices.Equal(subs, c.subs) {
				t.Fatalf("titulky %v, chci %v", subs, c.subs)
			}
			var got []string
			for _, a := range plan.Audio {
				got = append(got, a.Codec+"/"+itoa(a.Channels)+"/"+a.Op)
			}
			if !slices.Equal(got, c.audio) {
				t.Fatalf("zvuk %v, chci %v", got, c.audio)
			}
			out := Output(c.mf, plan)
			n := 0
			for _, s := range out.Streams {
				if s.Kind == "subtitle" {
					n++
				}
			}
			if n != c.subsAfter {
				t.Fatalf("vložených titulků %d, chci %d", n, c.subsAfter)
			}
			if again := Analyze(out, movie, "cs"); again.Action != ActionNone {
				t.Fatalf("druhá analýza: %s %v", again.Action, again.Reasons)
			}
			extracted := Extracted(plan, "/w")
			if len(extracted) != strings.Count(strings.Join(subs, ","), OpExtractSup) {
				t.Fatalf("vyjmuto %d", len(extracted))
			}
			for _, x := range extracted {
				if !strings.HasSuffix(x.File, ".sup") {
					t.Fatalf("vyjmuté PGS %s", x.File)
				}
			}
		})
	}

	// Bez údajů vynutit nejde.
	mf := file(src{container: "matroska", codec: "h264", w: 1280, h: 720})
	mf.VideoCodec = nil
	if plan := AnalyzeWith(mf, movie, "cs", accept); plan.Action != ActionReview || plan.Reasons[0] != ReasonNoProbe {
		t.Fatalf("bez údajů: %s %v", plan.Action, plan.Reasons)
	}
}
