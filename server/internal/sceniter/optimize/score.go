package optimize

import (
	"math"
	"slices"

	"mediater/internal/sceniter/stream"
)

// Priorita převodu: přínos / cena.
//
// Přínos je v „sekundách živého převodu obrazu“, které by trvalý převod
// serveru ušetřil (za OptimizeUsageDays): převod obrazu váží 1, převod zvuku
// 0,2 a přebalení 0,05 – podle toho, kolik CPU stojí. K historii se přičte
// očekávané zhlédnutí titulu, o který je zájem (rozkoukaný, na seznamu,
// nově přidaný), a malý technický základ podle počtu klientů, kteří soubor
// dnes nepřehrají přímo. Úspora místa má malou váhu (1 GB ≈ 1 min převodu),
// takže přijde na řadu po kompatibilitě.
//
// Cena je odhad doby trvalého převodu: délka / rychlost; rychlost se bere
// z dokončených úloh (Speeds), jinak z výchozích hodnot.

// Váhy režimů přehrávání (podíl práce CPU proti převodu obrazu).
var modeWeight = map[string]float64{
	stream.ModeTranscode:      1,
	stream.ModeTranscodeAudio: 0.2,
	stream.ModeRemux:          0.05,
	stream.ModeDirect:         0,
}

// Váhy zájmu o titul (očekávaný podíl jednoho zhlédnutí).
const (
	interestInProgress = 1.0
	interestWatchlist  = 0.6
	interestRecent     = 0.4
	// techBase: základ pro soubory bez historie (podíl jednoho zhlédnutí
	// na klienta, který soubor nepřehraje přímo).
	techBase = 0.05
	// spacePerGB: přínos ušetřeného GB v sekundách převodu.
	spacePerGB = 60.0
	// minCost: dolní mez ceny – rychlé úpravy nesmí mít nekonečné skóre.
	minCost = 30.0
	// unknownDuration: délka souboru bez údaje z ffprobe.
	unknownDuration = 40 * 60.0
	// refPixels je 1280×720 – rychlost kódování se přepočítává na něj.
	refPixels = 1280 * 720
)

// Speeds jsou rychlosti trvalého převodu (násobek přehrávání).
type Speeds struct {
	// Encode je rychlost nového kódování obrazu při 1280×720.
	Encode float64 `json:"encode"`
	// Copy je rychlost úprav bez kódování obrazu (přebalení, zvuk).
	Copy float64 `json:"copy"`
	// Measured: hodnoty jsou z dokončených úloh, ne výchozí.
	Measured bool `json:"measured"`
}

// DefaultSpeeds: x264 slow 720p bez GPU, přebalení s převodem zvuku.
func DefaultSpeeds() Speeds { return Speeds{Encode: 1.2, Copy: 40} }

// Interest je zájem uživatelů o titul souboru.
type Interest struct {
	InProgress bool // někdo má titul rozkoukaný
	Watchlist  bool // někdo ho má na seznamu „chci vidět“
	Recent     bool // nově přidaný soubor
}

// Usage je přehrávání souboru přes server (sekundy podle režimu).
type Usage struct {
	TranscodeSeconds int64
	AudioSeconds     int64
	RemuxSeconds     int64
}

// ScoreInput jsou údaje pro výpočet priority souboru.
type ScoreInput struct {
	Plan        Plan
	Usage       Usage
	Interest    Interest
	DurationSec float64
	SizeBytes   int64
	Speeds      Speeds
}

// Score je priorita převodu s rozpadem pro administraci.
type Score struct {
	// Value = Benefit / Cost × 1000 (zaokrouhleno); vyšší = dřív.
	Value float64 `json:"value"`
	// Benefit: vážené sekundy živého převodu, které převod ušetří.
	Benefit float64 `json:"benefit"`
	// Cost: odhad doby trvalého převodu v sekundách.
	Cost float64 `json:"cost"`
	// Factors: history, in_progress, watchlist, recent, clients, space.
	Factors []string `json:"factors"`
}

// EstimateCost odhadne dobu trvalého převodu v sekundách.
func EstimateCost(plan Plan, durationSec float64, sp Speeds) float64 {
	if durationSec <= 0 {
		durationSec = unknownDuration
	}
	def := DefaultSpeeds()
	if plan.Video.Op == OpEncode {
		speed := sp.Encode
		if speed <= 0 {
			speed = def.Encode
		}
		if px := plan.Video.Width * plan.Video.Height; px > 0 {
			speed *= float64(refPixels) / float64(px)
		}
		return durationSec / speed
	}
	speed := sp.Copy
	if speed <= 0 {
		speed = def.Copy
	}
	return durationSec / speed
}

// worstMode vrátí váhu nejdražšího režimu, který soubor dnes u klientů má,
// a kolik klientů ho nepřehraje přímo.
func worstMode(before map[string]string) (float64, int) {
	worst, n := 0.0, 0
	for _, m := range before {
		w := modeWeight[m]
		if w > 0 {
			n++
		}
		worst = math.Max(worst, w)
	}
	return worst, n
}

// ComputeScore spočítá prioritu převodu. Soubor bez doporučeného převodu
// (none, review) má nulu.
func ComputeScore(in ScoreInput) Score {
	if in.Plan.Action != ActionConvert && in.Plan.Action != ActionOptional {
		return Score{Factors: []string{}}
	}
	dur := in.DurationSec
	if dur <= 0 {
		dur = unknownDuration
	}
	s := Score{Factors: []string{}}
	// Historie: co server za sledované období skutečně převáděl.
	hist := float64(in.Usage.TranscodeSeconds)*modeWeight[stream.ModeTranscode] +
		float64(in.Usage.AudioSeconds)*modeWeight[stream.ModeTranscodeAudio] +
		float64(in.Usage.RemuxSeconds)*modeWeight[stream.ModeRemux]
	if hist > 0 {
		s.Factors = append(s.Factors, "history")
	}
	s.Benefit += hist

	worst, clients := worstMode(in.Plan.Before)
	// Zájem: očekávané zhlédnutí v nejdražším dnešním režimu.
	interest := 0.0
	for _, f := range []struct {
		on   bool
		w    float64
		name string
	}{
		{in.Interest.InProgress, interestInProgress, "in_progress"},
		{in.Interest.Watchlist, interestWatchlist, "watchlist"},
		{in.Interest.Recent, interestRecent, "recent"},
	} {
		if f.on {
			s.Factors = append(s.Factors, f.name)
			interest = math.Max(interest, f.w)
		}
	}
	s.Benefit += interest * dur * worst
	// Technický základ: klienti, kteří dnes soubor nepřehrají přímo.
	if clients > 0 {
		s.Factors = append(s.Factors, "clients")
		s.Benefit += techBase * float64(clients) * dur * worst
	}
	// Úspora místa (zmenšení obrazu): malá váha, po kompatibilitě.
	if in.Plan.Priority == PrioritySpace || (in.Plan.Video.Op == OpEncode && worst == 0) {
		s.Factors = append(s.Factors, "space")
		s.Benefit += float64(in.SizeBytes) / 1e9 * spacePerGB * 0.5
	}

	s.Cost = math.Max(EstimateCost(in.Plan, in.DurationSec, in.Speeds), minCost)
	s.Value = math.Round(s.Benefit / s.Cost * 1000)
	s.Benefit = math.Round(s.Benefit)
	s.Cost = math.Round(s.Cost)
	return s
}

// SpeedSample je rychlost jednoho dokončeného převodu.
type SpeedSample struct {
	Encode        bool // nové kódování obrazu (jinak přebalení / zvuk)
	Width, Height int  // výstup
	Speed         float64
}

// minSamples: kolik dokončených převodů je potřeba, aby změřená rychlost
// nahradila výchozí.
const minSamples = 3

// MeasuredSpeeds spočítá rychlosti z dokončených převodů (medián; kódování
// přepočtené na 1280×720). Kde je vzorků málo, zůstane výchozí hodnota.
func MeasuredSpeeds(samples []SpeedSample) Speeds {
	out := DefaultSpeeds()
	var enc, cp []float64
	for _, s := range samples {
		if s.Speed <= 0 {
			continue
		}
		if s.Encode {
			v := s.Speed
			if px := s.Width * s.Height; px > 0 {
				v *= float64(px) / float64(refPixels)
			}
			enc = append(enc, v)
		} else {
			cp = append(cp, s.Speed)
		}
	}
	if len(enc) >= minSamples {
		out.Encode, out.Measured = median(enc), true
	}
	if len(cp) >= minSamples {
		out.Copy, out.Measured = median(cp), true
	}
	return out
}

func median(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
