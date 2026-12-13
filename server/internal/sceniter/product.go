// Package sceniter zapojuje videoknihovnu (filmy a seriály) do serveru jako
// produkt. API je pod /api/v1/sceniter, schéma má vlastní řadu migrací a
// tabulky s prefixem sc_. Účty, přihlášení a role jsou společné s Libriterem.
package sceniter

import (
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"

	"mediater/internal/core/product"
	corestorage "mediater/internal/core/storage"
	"mediater/internal/sceniter/handler"
	"mediater/internal/sceniter/migrations"
	"mediater/internal/sceniter/optimize"
	"mediater/internal/sceniter/scanner"
	"mediater/internal/sceniter/service"
	"mediater/internal/sceniter/storage"
	"mediater/internal/sceniter/stream"
	"mediater/internal/sceniter/web"
)

// Product je Sceniter.
type Product struct {
	cfg Config
	h   *handler.Handler
}

func New() *Product { return &Product{} }

func (p *Product) Name() string      { return "sceniter" }
func (p *Product) Migrations() fs.FS { return migrations.FS }
func (p *Product) Web() fs.FS        { return web.FS() }

func (p *Product) Init(d product.Deps) error {
	p.cfg = LoadConfig(d.Cfg)
	cfg := p.cfg

	store := storage.New(d.DB)
	// Obsazení ze starého sloupce credits_json do tabulek osob (jednou, po migraci 004).
	if n, err := store.BackfillCredits(d.Ctx); err != nil {
		slog.Warn("přenos obsazení do sc_credits", "err", err)
	} else if n > 0 {
		slog.Info("obsazení přeneseno do sc_credits", "titulů", n)
	}
	// Metadata dodávají pluginy (TMDB, ČSFD, …); zdroj a jazyk pro
	// automatické párování nastavuje admin u každé knihovny.
	matcher := service.NewMatcher(store, d.Plugins, cfg.ImageRoot)
	matcher.Start(d.Ctx)
	if d.Plugins != nil {
		d.Plugins.OnChange(matcher.Kick) // nově nainstalovaný zdroj spáruje, co čeká
	}

	hls := stream.NewManager(cfg.TranscodeRoot, cfg.TranscodeMaxSessions, cfg.TranscodeMaxLightSessions, time.Duration(cfg.TranscodeIdleSeconds)*time.Second)
	if err := os.MkdirAll(cfg.TranscodeRoot, 0o755); err != nil {
		slog.Warn("TRANSCODE_ROOT nejde vytvořit – převody videa nepůjdou", "path", cfg.TranscodeRoot, "err", err)
	}
	hls.Start(d.Ctx)

	deps := handler.Deps{
		Store: store, Library: service.NewLibrary(store), Matcher: matcher, HLS: hls,
		Images: service.NewTitleImages(store, cfg.ImageRoot),
		Libs:   service.NewLibraries(store, cfg.VideoRoot, d.Plugins, nil),
		Subs:   stream.NewSubtitles(filepath.Join(cfg.TranscodeRoot, "subs")),
		Auth:   d.Auth, Audit: d.Audit,
		VideoRoot: cfg.VideoRoot, ImageRoot: cfg.ImageRoot, MaxHeight: cfg.TranscodeMaxHeight,
		Thumbs: d.Thumbs,
	}
	// Jména a e-maily uživatelů dodá jádro – úložiště Sceniteru tabulku users nečte.
	deps.Watching = service.NewWatching(store, d.Users)
	deps.Optimize = service.NewOptimization(store)

	if cfg.Enabled() {
		deps.Resources = service.NewResourceMonitor(d.Ctx, store)
		if err := os.MkdirAll(cfg.ImageRoot, 0o755); err != nil {
			slog.Warn("SCENITER_IMAGE_ROOT nejde vytvořit", "path", cfg.ImageRoot, "err", err)
		}
		scn := scanner.New(cfg.VideoRoot, store)
		// Fronta převodů vrátí přerušené výměny souborů dřív, než skener
		// projde knihovnu – jinak by originál bral jako smazaný.
		queue := optimize.NewRunner(cfg.Optimize, store, scn, hls)
		// Zapnutí a časové okno fronty jsou v administraci (tabulka settings).
		settings := corestorage.New(d.DB)
		sched, err := service.LoadQueueSchedule(d.Ctx, settings)
		if err != nil {
			slog.Warn("nastavení fronty převodů – platí výchozí (vypnuto)", "err", err)
		}
		opt := service.NewOptimization(store).WithQueue(queue, scn).WithSettings(settings)
		deps.Optimize = opt
		// Změna knihovny zneplatní spočítaná doporučení (cache analýzy).
		scn.OnChange = func() {
			matcher.Kick()
			opt.Invalidate()
		}
		queue.OnChange = opt.Invalidate
		queue.SetSchedule(sched)
		queue.Recover(d.Ctx)
		queue.Start(d.Ctx)
		opt.StartRescore(d.Ctx)
		scn.Start(d.Ctx, time.Duration(cfg.RescanMinutes)*time.Minute)
		deps.Scanner = scn
		// Změna knihoven (nová složka, vypnutí, smazání) spustí průchod.
		deps.Libs = service.NewLibraries(store, cfg.VideoRoot, d.Plugins, scn.RescanSoon)
		slog.Info("sceniter", "video_root", cfg.VideoRoot, "zdroje_metadat", len(matcher.Providers()), "ffmpeg", hls.Available(),
			"fronta_prevodu", sched.Enabled)
	} else {
		slog.Info("sceniter vypnutý – VIDEO_ROOT není nastaven")
	}

	p.h = handler.New(deps)
	return nil
}

func (p *Product) RegisterRoutes(r chi.Router) { p.h.Routes(r) }
