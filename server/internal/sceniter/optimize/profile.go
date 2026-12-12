// Package optimize navrhuje a provádí trvalý převod videí do formátu, který
// všichni klienti přehrají bez práce serveru: MP4, H.264 8 bitů, AAC stereo
// jako první stopa a původní prostorový zvuk jako další. Analýza (Analyze)
// je čistá funkce nad údaji z ffprobe; převod a výměnu souborů řídí fronta.
package optimize

import (
	"fmt"

	"mediater/internal/sceniter/model"
)

// Goal určuje, co převod sleduje.
type Goal string

const (
	// GoalCompat: jen to, co server dnes musí za běhu převádět nebo přebalovat.
	GoalCompat Goal = "compatibility"
	// GoalSpace: zmenšit obraz nad cílovou velikost, i když hraje přímo.
	GoalSpace Goal = "space"
	// GoalBoth: obojí (výchozí).
	GoalBoth Goal = "both"
)

// Profile je cíl převodu pro film nebo díl.
type Profile struct {
	Goal      Goal `json:"goal"`
	MaxWidth  int  `json:"max_width"`
	MaxHeight int  `json:"max_height"`
	// CRF a Preset pro x264; nižší CRF = vyšší kvalita i velikost.
	CRF    int    `json:"crf"`
	Preset string `json:"preset"`
	// StereoBitrate je datový tok nové stereo stopy AAC (kb/s).
	StereoBitrate int `json:"stereo_bitrate"`
}

// DefaultProfile je výchozí profil podle druhu titulu: film do 720p,
// díl seriálu do 360p.
func DefaultProfile(kind string) Profile {
	if kind == model.KindEpisode {
		return Profile{Goal: GoalBoth, MaxWidth: 640, MaxHeight: 360, CRF: 23, Preset: "slow", StereoBitrate: 128}
	}
	return Profile{Goal: GoalBoth, MaxWidth: 1280, MaxHeight: 720, CRF: 21, Preset: "slow", StereoBitrate: 160}
}

var presets = []string{"ultrafast", "superfast", "veryfast", "faster", "fast", "medium", "slow", "slower", "veryslow"}

// Validate zkontroluje hodnoty profilu (přichází z administrace).
func (p Profile) Validate() error {
	switch p.Goal {
	case GoalCompat, GoalSpace, GoalBoth:
	default:
		return fmt.Errorf("neznámý cíl %q", p.Goal)
	}
	if p.MaxWidth < 160 || p.MaxWidth > 3840 || p.MaxHeight < 120 || p.MaxHeight > 2160 {
		return fmt.Errorf("rozměry %d×%d mimo rozsah 160×120 až 3840×2160", p.MaxWidth, p.MaxHeight)
	}
	if p.CRF < 14 || p.CRF > 32 {
		return fmt.Errorf("CRF %d mimo rozsah 14–32", p.CRF)
	}
	ok := false
	for _, v := range presets {
		ok = ok || v == p.Preset
	}
	if !ok {
		return fmt.Errorf("neznámý preset %q", p.Preset)
	}
	if p.StereoBitrate < 64 || p.StereoBitrate > 320 {
		return fmt.Errorf("datový tok sterea %d kb/s mimo rozsah 64–320", p.StereoBitrate)
	}
	return nil
}
