// Package stream rozhoduje, jak video doručit klientovi, a doručuje ho:
// přímo (soubor s Range), přes HLS s přebalením (remux), s převodem zvuku,
// nebo s plným převodem obrazu i zvuku. Titulky převádí do WebVTT.
package stream

import (
	"slices"
	"strconv"
	"strings"

	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/scanner"
)

// Režimy přehrávání, od nejlevnějšího.
const (
	ModeDirect         = "direct"          // soubor tak, jak je, s Range
	ModeRemux          = "remux"           // HLS, obraz i zvuk beze změny
	ModeTranscodeAudio = "transcode_audio" // HLS, obraz beze změny, zvuk do AAC
	ModeTranscode      = "transcode"       // HLS, obraz do H.264, zvuk do AAC
)

// Profile popisuje, co klient umí přehrát bez pomoci serveru.
type Profile struct {
	Name       string
	Containers []string
	Video      []string
	Audio      []string
	// MaxHeight > 0 omezuje výšku obrazu pro přímé přehrání.
	MaxHeight int
	// Surround: klient chce vícekanálový zvuk (5.1), když ho titul má
	// v jeho jazyce. Jinak dostane přednost stereo stopa a převod zvuku
	// míří na AAC stereo.
	Surround bool
}

// Profiles jsou známé profily klientů: prohlížeče a televizní aplikace.
var Profiles = map[string]Profile{
	// Chrome, Firefox, Edge: <video> s MSE (hls.js). MKV ani AC3 neumí spolehlivě.
	"web": {
		Name:       "web",
		Containers: []string{"mp4", "webm"},
		Video:      []string{"h264", "vp8", "vp9", "av1"},
		Audio:      []string{"aac", "mp3", "opus", "vorbis", "flac"},
	},
	// Safari na macOS a iOS: nativní HLS, HEVC a AC3/E-AC3 umí.
	"safari": {
		Name:       "safari",
		Containers: []string{"mp4"},
		Video:      []string{"h264", "hevc"},
		Audio:      []string{"aac", "mp3", "ac3", "eac3", "flac", "alac"},
	},
	// Apple TV (AVPlayer): jako Safari – MP4/MOV a HLS, HEVC, Dolby zvuk.
	// MKV jde přes remux, obraz se nepřevádí.
	"tvos": {
		Name:       "tvos",
		Containers: []string{"mp4"},
		Video:      []string{"h264", "hevc"},
		Audio:      []string{"aac", "mp3", "ac3", "eac3", "flac", "alac"},
		Surround:   true,
	},
	// Google TV / Android TV (ExoPlayer): MKV přehraje přímo. AC3/E-AC3 umí
	// jen některé přístroje (passthrough do TV či receiveru) a AV1 jen novější
	// hardware, proto chybí – převod samotného zvuku je levný.
	"androidtv": {
		Name:       "androidtv",
		Containers: []string{"mp4", "matroska", "webm"},
		Video:      []string{"h264", "hevc", "vp9"},
		Audio:      []string{"aac", "mp3", "opus", "vorbis", "flac"},
	},
}

// ProfileFor vrátí profil podle jména; neznámé jméno dostane „web“.
func ProfileFor(name string) Profile {
	if p, ok := Profiles[strings.ToLower(name)]; ok {
		return p
	}
	return Profiles["web"]
}

// WithSurround doplní profilu Dolby kodeky (AC3, E-AC3) pro klienty, u kterých
// uživatel zapnul přenos prostorového zvuku (např. Android TV připojená k TV
// či receiveru s podporou Dolby).
func WithSurround(p Profile) Profile {
	audio := slices.Clone(p.Audio)
	for _, c := range []string{"ac3", "eac3"} {
		if !slices.Contains(audio, c) {
			audio = append(audio, c)
		}
	}
	p.Audio = audio
	p.Surround = true
	return p
}

// Stereo vypne u profilu přednost 5.1 (telefon, „vynutit stereo“). Kodeky
// zůstanou – přehrávač si Dolby stopu umí smíchat sám.
func Stereo(p Profile) Profile {
	p.Surround = false
	return p
}

// AudioChoice je přání klienta ke zvuku: Index ruční volba stopy, Language
// preferovaný jazyk (ISO 639-1/2, prázdný = jazyk výchozí stopy).
type AudioChoice struct {
	Index    *int
	Language string
}

// textSubtitleCodecs jsou vložené titulky, které jde převést do WebVTT.
// Obrázkové (hdmv_pgs_subtitle, dvd_subtitle) by se musely vypálit do obrazu.
var textSubtitleCodecs = []string{"subrip", "srt", "ass", "ssa", "mov_text", "webvtt", "text"}

// textSubtitleFormats jsou externí titulky, které umí Subtitles.External.
var textSubtitleFormats = []string{"srt", "vtt", "ass"}

// SubtitleOption je titulková stopa, kterou může klient zobrazit.
type SubtitleOption struct {
	// Key je „s<index streamu>“ u vložených, „x<uuid>“ u externích titulků.
	Key      string  `json:"key"`
	Language *string `json:"language,omitempty"`
	Title    *string `json:"title,omitempty"`
	Forced   bool    `json:"forced"`
	External bool    `json:"external"`
	Default  bool    `json:"default"`
}

// Decision je výsledek rozhodnutí o přehrávání.
type Decision struct {
	Mode       string           `json:"mode"`
	Reasons    []string         `json:"reasons"`
	AudioIndex *int             `json:"audio_index,omitempty"`
	Audio      []model.Stream   `json:"audio"`
	Subtitles  []SubtitleOption `json:"subtitles"`
	// Unsupported nese vložené titulky, které nejdou zobrazit (obrázkové).
	Unsupported []int `json:"unsupported_subtitles"`
	// AudioOut je zvuk, který klient v režimu Mode dostane. Klient ho vrací
	// do statistik přehrávání; nil = soubor nemá zvuk.
	AudioOut *AudioFormat `json:"audio_out,omitempty"`

	profile Profile
}

// AudioFormat je kodek a počet kanálů zvukové stopy.
type AudioFormat struct {
	Codec    string `json:"codec"`
	Channels int    `json:"channels,omitempty"`
}

// SetMode změní režim a přepočítá doručený zvuk.
func (d *Decision) SetMode(mode string) {
	d.Mode = mode
	d.AudioOut = nil
	if d.AudioIndex == nil {
		return
	}
	for _, s := range d.Audio {
		if s.Index == *d.AudioIndex {
			d.AudioOut = DeliveredAudio(mode, s, d.profile)
			return
		}
	}
}

// Výstup zvuku v HLS (Options.AudioCodec).
const (
	AudioCopy = "copy"
	AudioAAC  = "aac" // stereo
	AudioAC3  = "ac3" // 5.1
)

// hlsCopyAudio jsou kodeky, které jde při převodu obrazu kopírovat do fMP4
// segmentů beze změny (a které klienti v HLS spolehlivě hrají).
var hlsCopyAudio = []string{"aac", "ac3", "eac3"}

// AudioCodec řekne, jak má HLS převod naložit se zvukem, aby klient dostal
// d.AudioOut: kopírovat, nebo převést do AAC stereo či AC3 5.1.
func (d Decision) AudioCodec() string {
	if d.Mode == ModeRemux || d.AudioOut == nil {
		return AudioCopy
	}
	for _, s := range d.Audio {
		if d.AudioIndex != nil && s.Index == *d.AudioIndex {
			if d.AudioOut.Codec == deref(s.Codec) && d.AudioOut.Channels == channelsOf(s) && d.Mode != ModeTranscodeAudio {
				return AudioCopy
			}
		}
	}
	if d.AudioOut.Codec == AudioAC3 {
		return AudioAC3
	}
	return AudioAAC
}

// DeliveredAudio vrátí zvuk, který klient s profilem p v daném režimu
// dostane ze stopy src. Přímo a přebalením jde stopa beze změny. Převod
// zvuku dělá pro klienta s 5.1 z vícekanálové stopy AC3 5.1, jinak AAC
// stereo. Převod obrazu podporovaný zvuk kopíruje.
func DeliveredAudio(mode string, src model.Stream, p Profile) *AudioFormat {
	codec, ch := deref(src.Codec), channelsOf(src)
	stereo := &AudioFormat{Codec: "aac", Channels: 2}
	surround := p.Surround && ch > 2 && slices.Contains(p.Audio, "ac3")
	switch mode {
	case ModeTranscodeAudio:
		if surround {
			return &AudioFormat{Codec: "ac3", Channels: min(ch, 6)}
		}
		return stereo
	case ModeTranscode:
		if slices.Contains(hlsCopyAudio, codec) && slices.Contains(p.Audio, codec) && (ch <= 2 || p.Surround) {
			return &AudioFormat{Codec: codec, Channels: ch}
		}
		if surround {
			return &AudioFormat{Codec: "ac3", Channels: min(ch, 6)}
		}
		return stereo
	}
	return &AudioFormat{Codec: codec, Channels: ch}
}

// channelsOf vrátí počet kanálů stopy; neznámý se bere jako stereo.
func channelsOf(s model.Stream) int {
	if s.Channels == nil || *s.Channels <= 0 {
		return 2
	}
	return *s.Channels
}

// Decide vybere nejlevnější režim, ve kterém klient s profilem p soubor
// přehraje. audio je požadovaný index zvukové stopy (nil = podle profilu).
func Decide(mf model.MediaFile, p Profile, audio *int) Decision {
	return DecideAudio(mf, p, AudioChoice{Index: audio})
}

// DecideAudio je Decide s přáním ke zvuku (ruční stopa, preferovaný jazyk).
func DecideAudio(mf model.MediaFile, p Profile, want AudioChoice) Decision {
	d := Decision{Audio: []model.Stream{}, Subtitles: []SubtitleOption{}, Unsupported: []int{}, Reasons: []string{},
		profile: p}

	var audios []model.Stream
	for _, s := range mf.Streams {
		switch s.Kind {
		case "audio":
			audios = append(audios, s)
		case "subtitle":
			codec := deref(s.Codec)
			if slices.Contains(textSubtitleCodecs, codec) {
				d.Subtitles = append(d.Subtitles, SubtitleOption{Key: "s" + strconv.Itoa(s.Index),
					Language: s.Language, Title: s.Title, Forced: s.IsForced, Default: s.IsDefault})
			} else {
				d.Unsupported = append(d.Unsupported, s.Index)
			}
		}
	}
	for _, x := range mf.Subtitles {
		// Obrázkové (.sup, VobSub .sub) převést do WebVTT nejde – patří
		// jiným přehrávačům, Sceniter je nenabízí.
		if !slices.Contains(textSubtitleFormats, x.Format) {
			continue
		}
		d.Subtitles = append(d.Subtitles, SubtitleOption{Key: "x" + x.ID.String(),
			Language: x.Language, Forced: x.IsForced, External: true})
	}
	d.Audio = append(d.Audio, audios...)

	chosen := chooseAudio(audios, want, p)
	if chosen != nil {
		idx := chosen.Index
		d.AudioIndex = &idx
	}

	// Bez údajů z ffprobe rozhoduje jen kontejner podle přípony.
	if mf.VideoCodec == nil {
		c := containerFromPath(mf.FilePath)
		if slices.Contains(p.Containers, c) {
			d.SetMode(ModeDirect)
			d.Reasons = append(d.Reasons, "soubor nebyl prozkoumán, kontejner "+c+" klient zná")
		} else {
			d.SetMode(ModeTranscode)
			d.Reasons = append(d.Reasons, "soubor nebyl prozkoumán")
		}
		return d
	}

	container := deref(mf.Container)
	containerOK := slices.Contains(p.Containers, container)
	videoOK := slices.Contains(p.Video, *mf.VideoCodec) && !tenBitH264(mf) &&
		(p.MaxHeight == 0 || mf.Height == nil || *mf.Height <= p.MaxHeight)
	audioOK := chosen == nil || slices.Contains(p.Audio, deref(chosen.Codec))
	// Prohlížeč přehraje jen první zvukovou stopu souboru; jiná vybraná
	// stopa vyžaduje přebalení.
	firstAudio := chosen == nil || len(audios) == 0 || chosen.Index == audios[0].Index

	if !containerOK {
		d.Reasons = append(d.Reasons, "kontejner "+container+" klient nepřehraje")
	}
	if !videoOK {
		d.Reasons = append(d.Reasons, "obraz "+*mf.VideoCodec+" klient nepřehraje")
	}
	if !audioOK {
		d.Reasons = append(d.Reasons, "zvuk "+deref(chosen.Codec)+" klient nepřehraje")
	}
	if !firstAudio {
		d.Reasons = append(d.Reasons, "vybraná zvuková stopa není první")
	}

	switch {
	case containerOK && videoOK && audioOK && firstAudio:
		d.SetMode(ModeDirect)
	case videoOK && audioOK:
		d.SetMode(ModeRemux)
	case videoOK:
		d.SetMode(ModeTranscodeAudio)
	default:
		d.SetMode(ModeTranscode)
	}
	return d
}

// chooseAudio vybere zvukovou stopu: ruční volbu; jinak preferovaný jazyk
// (bez něj jazyk výchozí stopy) a v něm stopu, kterou klient nejlépe přehraje
// – klientovi s 5.1 vícekanálovou, ostatním stereo. Kvůli 5.1 se jazyk nikdy
// nemění. Komentáře a audiopopis se vyberou jen ručně (nebo když nic jiného není).
func chooseAudio(audios []model.Stream, want AudioChoice, p Profile) *model.Stream {
	if len(audios) == 0 {
		return nil
	}
	if want.Index != nil {
		for i := range audios {
			if audios[i].Index == *want.Index {
				return &audios[i]
			}
		}
	}
	var main []int
	for i, s := range audios {
		if !s.IsComment && !s.IsVisualImpaired {
			main = append(main, i)
		}
	}
	if len(main) == 0 {
		for i := range audios {
			main = append(main, i)
		}
	}

	lang, found := languageOf(want.Language), false
	if lang != "" {
		for _, i := range main {
			found = found || languageOf(deref(audios[i].Language)) == lang
		}
	}
	if !found {
		ref := main[0]
		for _, i := range main {
			if audios[i].IsDefault {
				ref = i
				break
			}
		}
		lang = languageOf(deref(audios[ref].Language))
	}

	best := -1
	for _, i := range main {
		if languageOf(deref(audios[i].Language)) != lang {
			continue
		}
		if best < 0 || betterAudio(audios[i], audios[best], p) {
			best = i
		}
	}
	return &audios[best]
}

// betterAudio řekne, jestli je stopa a pro klienta lepší než b (při shodě
// vyhrává dřívější, protože se volá v pořadí souboru).
func betterAudio(a, b model.Stream, p Profile) bool {
	if sa, sb := slices.Contains(p.Audio, deref(a.Codec)), slices.Contains(p.Audio, deref(b.Codec)); sa != sb {
		return sa
	}
	ca, cb := channelsOf(a), channelsOf(b)
	if p.Surround {
		if ca != cb {
			return ca > cb
		}
	} else if (ca <= 2) != (cb <= 2) {
		return ca <= 2
	}
	return a.IsDefault && !b.IsDefault
}

// languageOf sjednotí kód jazyka (cze, ces, cs → cs); neznámý vrátí malými
// písmeny, prázdný zůstane prázdný.
func languageOf(s string) string {
	if n := scanner.NormalizeLanguage(s); n != "" {
		return n
	}
	if l := strings.ToLower(strings.TrimSpace(s)); l != "und" {
		return l
	}
	return ""
}

// tenBitH264 – 10bitové H.264 (Hi10P) prohlížeče nedekódují.
func tenBitH264(mf model.MediaFile) bool {
	return deref(mf.VideoCodec) == "h264" && strings.Contains(deref(mf.PixFmt), "10")
}

func containerFromPath(p string) string {
	switch strings.ToLower(p[strings.LastIndex(p, ".")+1:]) {
	case "mp4", "m4v", "mov":
		return "mp4"
	case "webm":
		return "webm"
	case "mkv":
		return "matroska"
	}
	return ""
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
