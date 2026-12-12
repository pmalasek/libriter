package sceniter

import (
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"mediater/internal/core/config"
	"mediater/internal/sceniter/optimize"
)

// Config je konfigurace Sceniteru. Jádro o ní neví – produkt si ji čte sám
// z prostředí (a .env) přes pomocníky jádra.
type Config struct {
	// VideoRoot je kořen videoknihovny. Prázdný = Sceniter je vypnutý:
	// API vrací sceniter.disabled a scanner neběží. Které podsložky se
	// procházejí a jako co, nastavuje admin v knihovnách (sc_libraries).
	VideoRoot string
	// ImageRoot je adresář plakátů a obrázků ze zdrojů metadat.
	ImageRoot string
	// TranscodeRoot je pracovní adresář HLS převodů; obsah je dočasný.
	TranscodeRoot string
	// TranscodeMaxSessions omezuje souběžné plné převody obrazu (každý vytíží CPU).
	TranscodeMaxSessions int
	// TranscodeMaxLightSessions omezuje souběžná přebalení a převody
	// samotného zvuku – obraz se jen kopíruje, stojí zlomek plného převodu.
	TranscodeMaxLightSessions int
	// TranscodeIdleSeconds: převod, na který nikdo nesáhl, se po této době ukončí.
	TranscodeIdleSeconds int
	// TranscodeMaxHeight je strop výšky obrazu při plném převodu.
	TranscodeMaxHeight int
	// RescanMinutes > 0 zapne pravidelný průchod knihovnou (síťové disky, na
	// kterých fsnotify nefunguje).
	RescanMinutes int
	// Optimize je fronta trvalého převodu souborů (OPTIMIZE_*); výchozí vypnutá.
	Optimize optimize.QueueConfig
}

// LoadConfig načte konfiguraci Sceniteru.
func LoadConfig(c *config.Config) Config {
	cfg := Config{
		VideoRoot:                 c.EnvPath("VIDEO_ROOT", ""),
		ImageRoot:                 c.EnvPath("SCENITER_IMAGE_ROOT", ""),
		TranscodeRoot:             c.EnvPath("TRANSCODE_ROOT", ""),
		TranscodeMaxSessions:      c.EnvInt("TRANSCODE_MAX_SESSIONS", 2),
		TranscodeMaxLightSessions: c.EnvInt("TRANSCODE_MAX_LIGHT_SESSIONS", 8),
		TranscodeIdleSeconds:      c.EnvInt("TRANSCODE_IDLE_SECONDS", 60),
		TranscodeMaxHeight:        c.EnvInt("TRANSCODE_MAX_HEIGHT", 1080),
		RescanMinutes:             c.EnvInt("SCENITER_RESCAN_MINUTES", 0),
	}
	cfg.Optimize = optimize.QueueConfig{
		Enabled: envBool(c.EnvStr("OPTIMIZE_ENABLED", "false")),
		Nice:    min(max(c.EnvInt("OPTIMIZE_NICE", 19), 0), 19),
		Threads: max(c.EnvInt("OPTIMIZE_THREADS", 0), 0),
	}
	if v, err := strconv.ParseFloat(c.EnvStr("OPTIMIZE_MAX_LOAD", "0"), 64); err == nil && v > 0 {
		cfg.Optimize.MaxLoad = v
	}
	start, end, err := optimize.ParseWindow(c.EnvStr("OPTIMIZE_WINDOW", "00:00-06:00"))
	if err != nil {
		slog.Warn("OPTIMIZE_WINDOW je neplatné, použije se 00:00-06:00", "err", err)
		start, end = 0, 6*60
	}
	cfg.Optimize.WindowStart, cfg.Optimize.WindowEnd = start, end
	// Obrázky vedle obálek knih – kdo nastaví jen COVER_ROOT, chce data pohromadě.
	if cfg.ImageRoot == "" {
		cfg.ImageRoot = filepath.Join(filepath.Dir(c.Storage.CoverRoot), "sceniter-images")
	}
	if cfg.TranscodeRoot == "" {
		cfg.TranscodeRoot = filepath.Join(os.TempDir(), "mediater-transcode")
	}
	if cfg.TranscodeMaxSessions < 1 {
		cfg.TranscodeMaxSessions = 1
	}
	if cfg.TranscodeMaxLightSessions < 1 {
		cfg.TranscodeMaxLightSessions = 1
	}
	if cfg.TranscodeIdleSeconds < 10 {
		cfg.TranscodeIdleSeconds = 10
	}
	if cfg.TranscodeMaxHeight < 240 {
		cfg.TranscodeMaxHeight = 1080
	}
	return cfg
}

func envBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on", "ano":
		return true
	}
	return false
}

// Enabled řekne, jestli je videoknihovna nastavená.
func (c Config) Enabled() bool { return c.VideoRoot != "" }
