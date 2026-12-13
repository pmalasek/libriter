package optimize

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/stream"
)

// Action je doporučení pro soubor.
type Action string

const (
	ActionNone Action = "none" // vyhovuje
	// ActionConvert: doporučený převod (jde do hromadného výběru).
	ActionConvert Action = "convert"
	// ActionOptional: převod je možný, ale nevyplatí se automaticky (HEVC
	// v cílové velikosti hraje přímo všude kromě webu, H.264 by bylo větší).
	ActionOptional Action = "optional"
	// ActionReview: k ruční kontrole, do dávky nepatří (obrázkové titulky,
	// 7.1/Atmos/TrueHD, chybějící údaje z ffprobe).
	ActionReview Action = "review"
)

// Priority říká, co by převod ušetřil: transcode (živý převod obrazu),
// audio (převod zvuku), remux (přebalení), space (jen místo).
type Priority string

const (
	PriorityTranscode Priority = "transcode"
	PriorityAudio     Priority = "audio"
	PriorityRemux     Priority = "remux"
	PrioritySpace     Priority = "space"
	PriorityNone      Priority = ""
)

// Kódy důvodů (překládá je administrace).
const (
	ReasonNoProbe       = "no_probe"       // soubor nebyl prozkoumán / ffprobe selhal
	ReasonIncomplete    = "incomplete"     // chybí podrobné údaje (starší průzkum)
	ReasonHDR           = "hdr"            // HDR → SDR (tone mapping), jinde vybledlé barvy
	ReasonImageSubs     = "image_subs"     // obrázkové titulky (PGS, VobSub)
	ReasonSurround71    = "surround_71"    // 7.1, Atmos, TrueHD
	ReasonVideoCodec    = "video_codec"    // obraz není H.264 8 bitů
	ReasonHEVC          = "hevc"           // HEVC: web převádí, ostatní hrají
	ReasonTooLarge      = "too_large"      // obraz nad cílovou velikostí
	ReasonContainer     = "container"      // kontejner není MP4
	ReasonAudioCodec    = "audio_codec"    // zvuk, který MP4/klienti neumí
	ReasonMissingStereo = "missing_stereo" // jazyk bez kompatibilní stereo stopy
	ReasonAudioOrder    = "audio_order"    // kompatibilní stopa není první
	ReasonDTS           = "dts"            // DTS → AC3 5.1 (ztrátové)
	ReasonExtractASS    = "extract_ass"    // ASS titulky půjdou vedle videa
	ReasonExtractSup    = "extract_sup"    // PGS titulky půjdou vedle videa (.sup)
	ReasonEmbedSubs     = "embed_subs"     // textové titulky se vloží do MP4
)

// Druhy výstupních stop.
const (
	OpCopy   = "copy"
	OpAAC    = "aac"
	OpAC3    = "ac3"
	OpEncode = "encode"
	// OpExtractSup: titulky PGS se vyjmou vedle videa jako .sup (bez
	// převodu); textové jsou "mov_text" (vložit) a ASS "extract".
	OpExtractSup = "extract_sup"
)

// VideoPlan popisuje obraz výstupu.
type VideoPlan struct {
	// Op je copy (beze změny), nebo encode (x264).
	Op     string `json:"op"`
	Source int    `json:"source"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
	// Deinterlace: zdroj je prokládaný.
	Deinterlace bool `json:"deinterlace,omitempty"`
	// ToneMap: přenosová funkce HDR zdroje (smpte2084, arib-std-b67);
	// převod ho tone mappingem převede na SDR (BT.709).
	ToneMap string `json:"tone_map,omitempty"`
}

// AudioPlan je jedna výstupní zvuková stopa.
type AudioPlan struct {
	Source   int     `json:"source"`
	Op       string  `json:"op"` // copy | aac | ac3
	Codec    string  `json:"codec"`
	Channels int     `json:"channels"`
	Bitrate  int     `json:"bitrate,omitempty"` // kb/s u nové stopy
	Language *string `json:"language,omitempty"`
	Title    *string `json:"title,omitempty"`
	Default  bool    `json:"default"`
	Comment  bool    `json:"comment,omitempty"`
	VisualI  bool    `json:"visual_impaired,omitempty"`
	// Added: stopa vzniká navíc (stereo ke zdroji, který zůstává).
	Added bool `json:"added,omitempty"`
}

// SubtitlePlan je titulková stopa výstupu, nebo titulky vyjmuté vedle videa.
type SubtitlePlan struct {
	// Source je index vložené stopy; External ID externího souboru.
	Source   *int       `json:"source,omitempty"`
	External *uuid.UUID `json:"external,omitempty"`
	// Op: mov_text (vložit do MP4), extract (vložené ASS vedle videa jako .ass).
	Op       string  `json:"op"`
	Language *string `json:"language,omitempty"`
	Title    *string `json:"title,omitempty"`
	Forced   bool    `json:"forced"`
	Default  bool    `json:"default"`
}

// Plan je výsledek analýzy jednoho souboru.
type Plan struct {
	Action   Action   `json:"action"`
	Priority Priority `json:"priority"`
	Reasons  []string `json:"reasons"`
	// Lossy: co se převodem kvalitativně ztratí (video, dts).
	Lossy      []string          `json:"lossy"`
	Container  string            `json:"container"`
	Video      VideoPlan         `json:"video"`
	Audio      []AudioPlan       `json:"audio"`
	Subtitles  []SubtitlePlan    `json:"subtitles"`
	Before     map[string]string `json:"before"`
	After      map[string]string `json:"after"`
	Incomplete bool              `json:"incomplete"`
	// AddedBytes: odhad bajtů přidaných stop (jen bez nového kódování obrazu).
	AddedBytes int64 `json:"added_bytes,omitempty"`
}

// Klienti, pro které se porovnává režim před převodem a po něm.
var clientProfiles = []struct {
	Key     string
	Profile stream.Profile
}{
	{"web", stream.ProfileFor("web")},
	{"safari", stream.ProfileFor("safari")},
	{"tvos", stream.ProfileFor("tvos")},
	{"androidtv", stream.ProfileFor("androidtv")},
	{"androidtv_surround", stream.WithSurround(stream.ProfileFor("androidtv"))},
}

// ClientKeys jsou klíče v Plan.Before a Plan.After.
func ClientKeys() []string {
	out := make([]string, len(clientProfiles))
	for i, c := range clientProfiles {
		out[i] = c.Key
	}
	return out
}

// Modes vrátí režim přehrávání souboru pro každého klienta (výchozí stopa).
func Modes(mf model.MediaFile) map[string]string {
	out := make(map[string]string, len(clientProfiles))
	for _, c := range clientProfiles {
		out[c.Key] = stream.Decide(mf, c.Profile, nil).Mode
	}
	return out
}

var (
	// Zvuk, který jde do MP4 beze změny a který přehrávače znají.
	copyAudio = []string{"aac", "ac3", "eac3", "mp3"}
	// Stereo, které přehraje každý klient včetně prohlížečů.
	universalAudio = []string{"aac", "mp3"}
	textSubs       = []string{"subrip", "srt", "mov_text", "webvtt", "text"}
	pgsCodec       = "hdmv_pgs_subtitle"
	assSubs        = []string{"ass", "ssa"}
	hdrTransfers   = []string{"smpte2084", "arib-std-b67"}
	interlaced     = []string{"tt", "bb", "tb", "bt"}
)

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func intOr(p *int, def int) int {
	if p == nil {
		return def
	}
	return *p
}

// Analyze navrhne převod souboru mf (film nebo díl podle kind) do cílového
// formátu podle profilu. lang je preferovaný jazyk zvuku (jazyk knihovny),
// který rozhoduje o první stopě, když soubor nemá výchozí.
func Analyze(mf model.MediaFile, p Profile, lang string) Plan {
	return AnalyzeWith(mf, p, lang, Options{})
}

// Options mění rozbor souboru.
type Options struct {
	// AcceptLoss: správce přijal ztrátu („Převést i tak“) – obrázkové
	// titulky a zvuk nad 5.1 nejsou důvodem k ruční kontrole. PGS se vyjme
	// vedle videa (.sup), ostatní obrázkové titulky (VobSub) se zahodí, zvuk
	// nad 5.1 a TrueHD se převede na AC3 5.1. Soubor bez údajů zůstává
	// k ruční kontrole.
	AcceptLoss bool
}

// Ztráty, které plán s AcceptLoss přijímá (Plan.Lossy).
const (
	LossImageSubs = "image_subs" // obrázkové titulky se zahodí
	LossSurround  = "surround"   // 7.1 / Atmos / TrueHD → AC3 5.1
)

// AnalyzeWith je Analyze s volbami.
func AnalyzeWith(mf model.MediaFile, p Profile, lang string, opts Options) Plan {
	plan := Plan{Container: "mp4", Reasons: []string{}, Lossy: []string{}, Audio: []AudioPlan{},
		Subtitles: []SubtitlePlan{}, Before: Modes(mf), After: map[string]string{}}
	plan.Priority = priorityFromModes(plan.Before)

	if mf.VideoCodec == nil || mf.ProbeError != nil || mf.Width == nil || mf.Height == nil {
		plan.Action = ActionReview
		plan.Reasons = append(plan.Reasons, ReasonNoProbe)
		return plan
	}
	plan.Incomplete = mf.ProbeVersion < 2

	var video *model.Stream
	var audios, subs []model.Stream
	for i := range mf.Streams {
		s := mf.Streams[i]
		switch s.Kind {
		case "video":
			if video == nil {
				video = &mf.Streams[i]
			}
		case "audio":
			audios = append(audios, s)
		case "subtitle":
			subs = append(subs, s)
		}
	}

	review := []string{}
	// HDR se převede na SDR (tone mapping): HDR10 i HLG hraje přímo jen
	// HDR televize, prohlížeče a ostatní zařízení ukážou vybledlé barvy.
	hdr := ""
	if t := deref(mf.ColorTransfer); slices.Contains(hdrTransfers, t) {
		hdr = t
	}
	// Obrázkové titulky a zvuk nad 5.1 bez ztráty převést nejde: bez
	// souhlasu jdou k ruční kontrole, se souhlasem jsou jen důvodem.
	flag := func(reason string) {
		if opts.AcceptLoss {
			plan.Reasons = append(plan.Reasons, reason)
		} else {
			review = append(review, reason)
		}
	}
	for _, s := range subs {
		c := deref(s.Codec)
		if !slices.Contains(textSubs, c) && !slices.Contains(assSubs, c) {
			flag(ReasonImageSubs)
			break
		}
	}
	for _, a := range audios {
		if surround71(a) {
			flag(ReasonSurround71)
			break
		}
	}

	// ---- obraz ----
	codec, pix := *mf.VideoCodec, deref(mf.PixFmt)
	h264OK := codec == "h264" && (pix == "" || pix == "yuv420p" || pix == "yuvj420p") &&
		!strings.Contains(strings.ToLower(deref(mf.VideoProfile)), "4:2:2")
	dispW, dispH := displaySize(mf)
	tooLarge := dispW > p.MaxWidth || dispH > p.MaxHeight
	encode := false
	optional := false
	switch {
	case h264OK:
	case codec == "hevc" && !tooLarge:
		// HEVC v cílové velikosti hraje přímo na TV, v Safari i v telefonech.
		plan.Reasons = append(plan.Reasons, ReasonHEVC)
		optional = p.Goal != GoalSpace
		encode = optional
	default:
		if p.Goal != GoalSpace {
			plan.Reasons = append(plan.Reasons, ReasonVideoCodec)
			encode = true
		}
	}
	if tooLarge && p.Goal != GoalCompat {
		plan.Reasons = append(plan.Reasons, ReasonTooLarge)
		encode = true
		optional = false
	}
	if hdr != "" && (encode || p.Goal != GoalSpace) {
		plan.Reasons = append(plan.Reasons, ReasonHDR)
		encode = true
		optional = false
	}
	plan.Video = VideoPlan{Op: OpCopy, Width: intOr(mf.Width, 0), Height: intOr(mf.Height, 0)}
	if video != nil {
		plan.Video.Source = video.Index
	}
	if encode {
		w, h := fitBox(dispW, dispH, p.MaxWidth, p.MaxHeight)
		plan.Video = VideoPlan{Op: OpEncode, Source: plan.Video.Source, Width: w, Height: h,
			Deinterlace: slices.Contains(interlaced, deref(mf.FieldOrder)), ToneMap: hdr}
		plan.Lossy = append(plan.Lossy, "video")
		if hdr != "" {
			plan.Lossy = append(plan.Lossy, "hdr")
		}
	}

	// ---- kontejner ----
	if deref(mf.Container) != "mp4" {
		plan.Reasons = append(plan.Reasons, ReasonContainer)
	}

	// ---- zvuk ----
	audioPlans, audioReasons, dts, downmixed := planAudio(audios, p, lang, opts.AcceptLoss)
	plan.Audio = audioPlans
	plan.Reasons = append(plan.Reasons, audioReasons...)
	if dts {
		plan.Lossy = append(plan.Lossy, "dts")
	}
	if downmixed {
		plan.Lossy = append(plan.Lossy, LossSurround)
	}

	// ---- titulky ----
	defaultSub := false
	for _, s := range subs {
		c := deref(s.Codec)
		idx := s.Index
		sp := SubtitlePlan{Source: &idx, Language: s.Language, Title: s.Title, Forced: s.IsForced}
		switch {
		case slices.Contains(textSubs, c):
			sp.Op = "mov_text"
			sp.Default = s.IsDefault && !defaultSub
			defaultSub = defaultSub || sp.Default
		case slices.Contains(assSubs, c):
			sp.Op = "extract"
			plan.Reasons = append(plan.Reasons, ReasonExtractASS)
		case c == pgsCodec && opts.AcceptLoss:
			sp.Op = OpExtractSup
			if !slices.Contains(plan.Reasons, ReasonExtractSup) {
				plan.Reasons = append(plan.Reasons, ReasonExtractSup)
			}
		default:
			if opts.AcceptLoss && !slices.Contains(plan.Lossy, LossImageSubs) {
				plan.Lossy = append(plan.Lossy, LossImageSubs)
			}
			continue
		}
		plan.Subtitles = append(plan.Subtitles, sp)
	}
	embedExternal := false
	for _, x := range mf.Subtitles {
		if x.Format != "srt" && x.Format != "vtt" {
			continue
		}
		id := x.ID
		plan.Subtitles = append(plan.Subtitles, SubtitlePlan{External: &id, Op: "mov_text", Language: x.Language, Forced: x.IsForced})
		embedExternal = true
	}

	// ---- výsledek ----
	// Cíl „jen úspora“ převádí jen kvůli velikosti; obal, zvuk a titulky se
	// upraví, když se soubor převádí tak jako tak.
	work := encode || p.Goal != GoalSpace && (slices.Contains(plan.Reasons, ReasonContainer) ||
		len(audioReasons) > 0 || slices.Contains(plan.Reasons, ReasonExtractASS) ||
		slices.Contains(plan.Reasons, ReasonExtractSup))
	if work && embedExternal {
		// Externí titulky samy o sobě převod nevyvolají; když se soubor
		// převádí, vloží se.
		plan.Reasons = append(plan.Reasons, ReasonEmbedSubs)
	}
	if !work {
		plan.Subtitles = []SubtitlePlan{}
	}

	switch {
	case len(review) > 0:
		plan.Action = ActionReview
		plan.Reasons = append(review, plan.Reasons...)
	case !work:
		plan.Action = ActionNone
	case optional:
		plan.Action = ActionOptional
	default:
		plan.Action = ActionConvert
	}
	if plan.Incomplete && plan.Action != ActionNone {
		plan.Reasons = append(plan.Reasons, ReasonIncomplete)
	}
	if plan.Action == ActionNone {
		plan.After = plan.Before
		plan.Priority = PriorityNone
		return plan
	}
	if plan.Priority == PriorityNone && encode {
		plan.Priority = PrioritySpace
	}
	plan.After = Modes(Output(mf, plan))
	if !encode && mf.DurationSec != nil {
		for _, a := range plan.Audio {
			if a.Op != OpCopy {
				plan.AddedBytes += int64(*mf.DurationSec * float64(a.Bitrate) * 1000 / 8)
			}
		}
	}
	return plan
}

// priorityFromModes vrátí nejdražší režim, který server pro některého
// klienta dnes dělá.
func priorityFromModes(modes map[string]string) Priority {
	best := PriorityNone
	rank := map[Priority]int{PriorityNone: 0, PriorityRemux: 1, PriorityAudio: 2, PriorityTranscode: 3}
	for _, m := range modes {
		var p Priority
		switch m {
		case stream.ModeTranscode:
			p = PriorityTranscode
		case stream.ModeTranscodeAudio:
			p = PriorityAudio
		case stream.ModeRemux:
			p = PriorityRemux
		default:
			continue
		}
		if rank[p] > rank[best] {
			best = p
		}
	}
	return best
}

// displaySize vrátí zobrazované rozměry: s poměrem pixelů a otočením.
func displaySize(mf model.MediaFile) (int, int) {
	w, h := float64(intOr(mf.Width, 0)), float64(intOr(mf.Height, 0))
	if num, den, ok := ratio(deref(mf.SampleAspect)); ok && num != den {
		w = w * float64(num) / float64(den)
	}
	if r := intOr(mf.Rotation, 0); r == 90 || r == -90 || r == 270 || r == -270 {
		w, h = h, w
	}
	return int(math.Round(w)), int(math.Round(h))
}

func ratio(s string) (int, int, bool) {
	a, b, ok := strings.Cut(s, ":")
	if !ok {
		return 0, 0, false
	}
	n, err1 := strconv.Atoi(a)
	d, err2 := strconv.Atoi(b)
	if err1 != nil || err2 != nil || n <= 0 || d <= 0 {
		return 0, 0, false
	}
	return n, d, true
}

// fitBox zmenší rozměry do rámečku maxW×maxH se zachováním poměru stran;
// nikdy nezvětšuje. Výsledek má sudé rozměry (yuv420p).
func fitBox(w, h, maxW, maxH int) (int, int) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	scale := math.Min(1, math.Min(float64(maxW)/float64(w), float64(maxH)/float64(h)))
	even := func(v float64) int {
		n := int(math.Round(v/2)) * 2
		return max(n, 2)
	}
	return even(float64(w) * scale), even(float64(h) * scale)
}

// surround71 řekne, jestli stopa má víc než 5.1 nebo objektový zvuk
// (TrueHD, Atmos, E-AC3 JOC) – ten se bez ztráty převést nedá.
func surround71(a model.Stream) bool {
	c, prof := deref(a.Codec), strings.ToLower(deref(a.Profile))
	return intOr(a.Channels, 2) > 6 || c == "truehd" || strings.Contains(prof, "atmos") || strings.Contains(prof, "joc")
}

// planAudio sestaví zvukové stopy výstupu. Pro každý jazyk zajistí stereo,
// které přehraje každý klient, a ponechá prostorový zvuk. První a výchozí je
// stereo preferovaného jazyka. downmix = zvuk nad 5.1 převést na AC3 5.1
// i u kodeku, který by šel zkopírovat. Vrací důvody, příznak převodu DTS
// a příznak převodu zvuku nad 5.1.
func planAudio(audios []model.Stream, p Profile, prefLang string, downmix bool) ([]AudioPlan, []string, bool, bool) {
	if len(audios) == 0 {
		return []AudioPlan{}, nil, false, false
	}
	reasons := []string{}
	dts := false
	downmixed := false
	add := func(r string) {
		if !slices.Contains(reasons, r) {
			reasons = append(reasons, r)
		}
	}

	// Převod každé stopy, jak je.
	converted := make([]AudioPlan, len(audios))
	for i, a := range audios {
		c, ch := deref(a.Codec), intOr(a.Channels, 2)
		ap := AudioPlan{Source: a.Index, Op: OpCopy, Codec: c, Channels: ch, Language: a.Language, Title: a.Title,
			Comment: a.IsComment, VisualI: a.IsVisualImpaired}
		switch {
		case slices.Contains(copyAudio, c) && !(downmix && ch > 6):
		case ch >= 6:
			// DTS, FLAC či PCM 5.1 → AC3 5.1 pro TV; 7.1 a TrueHD jen se
			// souhlasem se ztrátou (jinak jde soubor k ruční kontrole).
			ap.Op, ap.Codec, ap.Channels, ap.Bitrate = OpAC3, "ac3", 6, 640
			add(ReasonAudioCodec)
			if c == "dts" {
				dts = true
				add(ReasonDTS)
			}
			if downmix && surround71(a) {
				downmixed = true
			}
		default:
			ap.Op, ap.Codec, ap.Channels, ap.Bitrate = OpAAC, "aac", min(ch, 2), p.StereoBitrate
			add(ReasonAudioCodec)
		}
		converted[i] = ap
	}

	// Pořadí jazyků: preferovaný (výchozí stopa souboru, jinak jazyk
	// knihovny), pak ostatní v pořadí souboru.
	langOf := func(a AudioPlan) string { return strings.ToLower(deref(a.Language)) }
	first := ""
	for _, a := range audios {
		if a.IsDefault && !a.IsComment && !a.IsVisualImpaired {
			first = strings.ToLower(deref(a.Language))
			break
		}
	}
	if first == "" {
		for _, a := range converted {
			if !a.Comment && !a.VisualI && langOf(a) == strings.ToLower(prefLang) {
				first = prefLang
				break
			}
		}
	}
	if first == "" {
		for _, a := range converted {
			if !a.Comment && !a.VisualI {
				first = langOf(a)
				break
			}
		}
	}
	langs := []string{first}
	for _, a := range converted {
		if l := langOf(a); !a.Comment && !a.VisualI && !slices.Contains(langs, l) {
			langs = append(langs, l)
		}
	}

	isStereo := func(a AudioPlan) bool { return slices.Contains(universalAudio, a.Codec) && a.Channels <= 2 }
	out := []AudioPlan{}
	for _, l := range langs {
		var group []AudioPlan
		for _, a := range converted {
			if !a.Comment && !a.VisualI && langOf(a) == l {
				group = append(group, a)
			}
		}
		if len(group) == 0 {
			continue
		}
		var stereo []AudioPlan
		var rest []AudioPlan
		for _, a := range group {
			if isStereo(a) {
				stereo = append(stereo, a)
			} else {
				rest = append(rest, a)
			}
		}
		if len(stereo) == 0 {
			// Stereo ze stopy s nejvíce kanály téže zvukové verze.
			src := group[0]
			for _, a := range group {
				if a.Channels > src.Channels {
					src = a
				}
			}
			stereo = []AudioPlan{{Source: src.Source, Op: OpAAC, Codec: "aac", Channels: 2, Bitrate: p.StereoBitrate,
				Language: src.Language, Title: nil, Added: true}}
			add(ReasonMissingStereo)
		}
		out = append(out, stereo...)
		out = append(out, rest...)
	}
	for _, a := range converted {
		if a.Comment || a.VisualI {
			out = append(out, a)
		}
	}
	if len(out) > 0 {
		out[0].Default = true
	}
	// Kompatibilní stopa nebyla první (prohlížeč hraje jen první).
	if len(reasons) == 0 && len(out) > 0 && (out[0].Source != audios[0].Index || out[0].Added) {
		add(ReasonAudioOrder)
	}
	return out, reasons, dts, downmixed
}

// Output popíše soubor, který převod podle plánu vytvoří – pro porovnání
// režimů po převodu a pro kontrolu výsledku.
func Output(mf model.MediaFile, plan Plan) model.MediaFile {
	out := model.MediaFile{ID: mf.ID, FilePath: mf.FilePath, DurationSec: mf.DurationSec, ProbeVersion: 2,
		Subtitles: []model.ExternalSubtitle{}}
	container := "mp4"
	out.Container = &container
	codec, pix := deref(mf.VideoCodec), deref(mf.PixFmt)
	w, h := plan.Video.Width, plan.Video.Height
	if plan.Video.Op == OpEncode {
		codec, pix = "h264", "yuv420p"
		sar := "1:1"
		out.SampleAspect = &sar
	} else {
		out.SampleAspect, out.FieldOrder = mf.SampleAspect, mf.FieldOrder
	}
	out.VideoCodec, out.PixFmt, out.Width, out.Height = &codec, &pix, &w, &h
	out.ColorTransfer, out.Rotation = mf.ColorTransfer, mf.Rotation
	if plan.Video.Op == OpEncode {
		out.Rotation = nil
	}
	if plan.Video.ToneMap != "" {
		sdr := "bt709"
		out.ColorTransfer = &sdr
	}
	idx := 0
	out.Streams = []model.Stream{{Index: idx, Kind: "video", Codec: &codec}}
	for _, a := range plan.Audio {
		idx++
		c, ch := a.Codec, a.Channels
		out.Streams = append(out.Streams, model.Stream{Index: idx, Kind: "audio", Codec: &c, Channels: &ch,
			Language: a.Language, Title: a.Title, IsDefault: a.Default, IsComment: a.Comment, IsVisualImpaired: a.VisualI})
	}
	for _, s := range plan.Subtitles {
		if s.Op != "mov_text" {
			continue
		}
		idx++
		c := "mov_text"
		out.Streams = append(out.Streams, model.Stream{Index: idx, Kind: "subtitle", Codec: &c, Language: s.Language,
			Title: s.Title, IsDefault: s.Default, IsForced: s.Forced})
	}
	// Externí titulky, které se nevkládají (ASS, MicroDVD), zůstávají vedle.
	for _, x := range mf.Subtitles {
		if x.Format != "srt" && x.Format != "vtt" {
			out.Subtitles = append(out.Subtitles, x)
		}
	}
	return out
}
