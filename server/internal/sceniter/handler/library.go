package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"mediater/internal/core/httpx"
	"mediater/internal/core/imagestore"
	"mediater/internal/core/plugin"
	coreservice "mediater/internal/core/service"
	"mediater/internal/sceniter/model"
	"mediater/internal/sceniter/scanner"
	"mediater/internal/sceniter/service"
	"mediater/internal/sceniter/storage"
	"mediater/internal/sceniter/stream"
)

// GET /sceniter/images/{name}
func (h *Handler) Image(w http.ResponseWriter, r *http.Request) {
	path, ok := imagestore.Resolve(h.ImageRoot, chi.URLParam(r, "name"))
	if !ok {
		writeError(w, http.StatusNotFound, "image.not_found", "obrázek nenalezen")
		return
	}
	// Název obrázku se při změně nemění, klient přidává ?v=updated_at.
	// ?w= pošle zmenšeninu pro mřížku.
	w.Header().Set("Cache-Control", "public, max-age=604800")
	h.Thumbs.ServeFile(w, r, path)
}

// GET /sceniter/home
func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	home, err := h.Library.Home(r.Context(), userID(r))
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, home)
}

// libraryQuery přečte ?library=<uuid>; prázdné = všechny knihovny.
func libraryQuery(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	v := r.URL.Query().Get("library")
	if v == "" {
		return uuid.Nil, true
	}
	id, err := uuid.Parse(v)
	if err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid_id", "neplatné ID knihovny")
		return uuid.Nil, false
	}
	return id, true
}

// listPage přečte ?limit=&offset=; bez limitu platí výchozí velikost stránky.
func listPage(r *http.Request) httpx.PageParams {
	p, paged := httpx.ParsePage(r)
	if !paged {
		p = httpx.PageParams{Limit: httpx.DefaultPageLimit}
	}
	return p
}

// GET /sceniter/movies?library=&q=&genre=&sort=title|year|added|rating&dir=asc|desc&limit=&offset=
//
// Stránka štíhlých záznamů (model.MovieSummary) a celkový počet.
func (h *Handler) Movies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lib, ok := libraryQuery(w, r)
	if !ok {
		return
	}
	page := listPage(r)
	f := storage.MovieFilter{Library: lib, Query: q.Get("q"), Genre: q.Get("genre"), Sort: q.Get("sort"), Dir: q.Get("dir")}
	h.writeMoviePage(w, r, f, page)
}

func (h *Handler) writeMoviePage(w http.ResponseWriter, r *http.Request, f storage.MovieFilter, page httpx.PageParams) {
	total, err := h.Store.CountMovies(r.Context(), f)
	if writeStoreError(w, err, "movie.not_found") {
		return
	}
	f.Limit, f.Offset = page.Limit, page.Offset
	movies := []model.Movie{}
	if page.Offset < total {
		if movies, err = h.Store.ListMovies(r.Context(), f); writeStoreError(w, err, "movie.not_found") {
			return
		}
	}
	writeJSON(w, http.StatusOK, httpx.NewPage(model.MovieSummaries(movies), total, page))
}

func (h *Handler) writeShowPage(w http.ResponseWriter, r *http.Request, f storage.ShowFilter, page httpx.PageParams) {
	total, err := h.Store.CountShows(r.Context(), f)
	if writeStoreError(w, err, "show.not_found") {
		return
	}
	f.Limit, f.Offset = page.Limit, page.Offset
	shows := []model.Show{}
	if page.Offset < total {
		if shows, err = h.Store.ListShows(r.Context(), f); writeStoreError(w, err, "show.not_found") {
			return
		}
	}
	writeJSON(w, http.StatusOK, httpx.NewPage(model.ShowSummaries(shows), total, page))
}

// GET /sceniter/movies/{id}
func (h *Handler) Movie(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	m, err := h.Library.Movie(r.Context(), userID(r), id)
	if writeStoreError(w, err, "movie.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, m)
}

// GET /sceniter/shows?library=&q=&genre=&sort=&dir=&limit=&offset=
//
// Stránka štíhlých záznamů (model.ShowSummary) a celkový počet.
func (h *Handler) Shows(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	lib, ok := libraryQuery(w, r)
	if !ok {
		return
	}
	f := storage.ShowFilter{Library: lib, Query: q.Get("q"), Genre: q.Get("genre"), Sort: q.Get("sort"), Dir: q.Get("dir")}
	h.writeShowPage(w, r, f, listPage(r))
}

// GET /sceniter/shows/{id}
func (h *Handler) Show(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	s, err := h.Library.Show(r.Context(), userID(r), id)
	if writeStoreError(w, err, "show.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, s)
}

// GET /sceniter/shows/{id}/seasons/{number} – díly jedné řady s rozkoukaností.
func (h *Handler) Season(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	number, err := strconv.Atoi(chi.URLParam(r, "number"))
	if err != nil || number < 0 {
		writeError(w, http.StatusBadRequest, "request.invalid_id", "neplatné číslo řady")
		return
	}
	season, err := h.Library.Season(r.Context(), userID(r), id, number)
	if writeStoreError(w, err, "show.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, season)
}

// GET /sceniter/episodes/{id} – díl se soubory, rozkoukaností a dalším dílem.
func (h *Handler) Episode(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	ctx := r.Context()
	e, err := h.Store.GetEpisode(ctx, id)
	if writeStoreError(w, err, "episode.not_found") {
		return
	}
	files, err := h.Store.ListMedia(ctx, nil, &id)
	if writeStoreError(w, err, "episode.not_found") {
		return
	}
	progress, err := h.Store.GetProgress(ctx, userID(r), nil, &id)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		writeStoreError(w, err, "episode.not_found")
		return
	}
	next, err := h.Store.NextEpisode(ctx, id)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		writeStoreError(w, err, "episode.not_found")
		return
	}
	show, err := h.Store.GetShow(ctx, e.ShowID)
	if writeStoreError(w, err, "show.not_found") {
		return
	}
	if err := h.Library.ApplyUserAspect(ctx, userID(r), nil, show); err != nil {
		writeStoreError(w, err, "show.not_found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"episode": e, "show": show, "files": files, "progress": progress, "next": next,
	})
}

// GET /sceniter/genres?library= – bez knihovny žánry ze všech knihoven.
func (h *Handler) Genres(w http.ResponseWriter, r *http.Request) {
	lib, ok := libraryQuery(w, r)
	if !ok {
		return
	}
	g, err := h.Store.Genres(r.Context(), lib)
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, g)
}

// GET /sceniter/search?q= – filmy a seriály podle názvu.
func (h *Handler) Search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"movies": []model.Movie{}, "shows": []model.Show{}, "people": []model.Person{}})
		return
	}
	movies, err := h.Store.ListMovies(r.Context(), storage.MovieFilter{Query: q, Limit: 30})
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	shows, err := h.Store.ListShows(r.Context(), storage.ShowFilter{Query: q, Limit: 30})
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	people, err := h.Store.SearchPeople(r.Context(), q, 20)
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"movies": movies, "shows": shows, "people": people})
}

// ---- rozkoukanost ----

// GET /sceniter/progress?in_progress=1
func (h *Handler) ListProgress(w http.ResponseWriter, r *http.Request) {
	list, err := h.Store.ListProgress(r.Context(), userID(r), storage.ProgressFilter{
		InProgress: r.URL.Query().Get("in_progress") == "1", Limit: 500,
	})
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// PUT /sceniter/progress – pozice z přehrávače, který je právě online.
// O pořadí rozhoduje čas serveru: hodiny zařízení (TV, prohlížeč) můžou jít
// špatně a novější pozice z jiného zařízení by pak prohrála. recorded_at
// z těla se proto ignoruje; časy z klienta má jen offline dávka (/progress/sync).
// 409 progress.stale tu tak nastane jen výjimečně (souběh se starší dávkou).
func (h *Handler) SaveProgress(w http.ResponseWriter, r *http.Request) {
	var req service.ProgressRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid_body", "neplatný formát požadavku")
		return
	}
	req.RecordedAt = nil
	err := h.Library.SaveProgress(r.Context(), userID(r), req)
	switch {
	case errors.Is(err, storage.ErrStale):
		writeError(w, http.StatusConflict, "progress.stale", "na serveru je novější pozice")
	case errors.Is(err, storage.ErrDuplicateEvent):
		w.WriteHeader(http.StatusNoContent)
	case writeStoreError(w, err, "sceniter.not_found"):
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// POST /sceniter/progress/sync – dávka pozic z offline zařízení (budoucí TV
// klienti). Každá událost má event_id; opakovaná dávka se nezapočte dvakrát.
//
// Časy událostí jsou z hodin zařízení. sent_at (hodiny zařízení při odeslání)
// dovolí změřit, o kolik se liší od serveru, a časy přepočítat na serverové.
// Bez sent_at platí časy tak, jak jsou (s oříznutím budoucnosti v service).
func (h *Handler) SyncProgress(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DeviceID string                    `json:"device_id"`
		SentAt   *time.Time                `json:"sent_at"`
		Events   []service.ProgressRequest `json:"events"`
	}
	if err := readJSON(r, &req); err != nil || len(req.Events) > 500 {
		writeError(w, http.StatusBadRequest, "request.invalid_body", "neplatný formát požadavku (max. 500 událostí)")
		return
	}
	var skew time.Duration
	if req.SentAt != nil {
		skew = time.Since(*req.SentAt)
	}
	type result struct {
		EventID *uuid.UUID `json:"event_id"`
		Status  string     `json:"status"`
		Error   string     `json:"error,omitempty"`
	}
	out := make([]result, 0, len(req.Events))
	for _, ev := range req.Events {
		if ev.DeviceID == "" {
			ev.DeviceID = req.DeviceID
		}
		if ev.RecordedAt != nil && skew != 0 {
			at := ev.RecordedAt.Add(skew)
			ev.RecordedAt = &at
		}
		res := result{EventID: ev.EventID, Status: "applied"}
		if ev.EventID == nil {
			res.Status, res.Error = "rejected", "chybí event_id"
			out = append(out, res)
			continue
		}
		err := h.Library.SaveProgress(r.Context(), userID(r), ev)
		switch {
		case err == nil:
		case errors.Is(err, storage.ErrStale):
			res.Status = "stale"
		case errors.Is(err, storage.ErrDuplicateEvent):
			res.Status = "duplicate"
		case errors.Is(err, service.ErrInvalid), errors.Is(err, storage.ErrNotFound):
			res.Status, res.Error = "rejected", err.Error()
		default:
			writeStoreError(w, err, "sceniter.not_found")
			return
		}
		out = append(out, res)
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

// POST /sceniter/playback/error – chyba přehrávače do statistik: přechod na
// dražší režim (escalate), nezdařené přehrání (failed) nebo plný server (busy).
func (h *Handler) PlaybackError(w http.ResponseWriter, r *http.Request) {
	var req service.PlaybackErrorRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid_body", "neplatný formát požadavku")
		return
	}
	err := h.Library.RecordPlaybackError(r.Context(), userID(r), req)
	switch {
	case errors.Is(err, service.ErrInvalid):
		writeError(w, http.StatusBadRequest, "validation.invalid", err.Error())
	case writeStoreError(w, err, "sceniter.not_found"):
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// PUT /sceniter/progress/{kind}/{id}/watched – označit jako zhlédnuté.
func (h *Handler) MarkWatched(w http.ResponseWriter, r *http.Request) {
	h.setWatched(w, r, true)
}

// DELETE /sceniter/progress/{kind}/{id} – označit jako nezhlédnuté.
func (h *Handler) ResetProgress(w http.ResponseWriter, r *http.Request) {
	h.setWatched(w, r, false)
}

func (h *Handler) setWatched(w http.ResponseWriter, r *http.Request, watched bool) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	if writeStoreError(w, h.Library.MarkWatched(r.Context(), userID(r), chi.URLParam(r, "kind"), id, watched), "sceniter.not_found") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- seznam a hodnocení ----

// GET /sceniter/watchlist
func (h *Handler) Watchlist(w http.ResponseWriter, r *http.Request) {
	list, err := h.Library.Watchlist(r.Context(), userID(r))
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// titleRef přečte {kind}/{id} pro film nebo seriál.
func titleRef(w http.ResponseWriter, r *http.Request) (movieID, showID *uuid.UUID, ok bool) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return nil, nil, false
	}
	switch chi.URLParam(r, "kind") {
	case model.KindMovie:
		return &id, nil, true
	case model.KindShow:
		return nil, &id, true
	}
	writeError(w, http.StatusBadRequest, "validation.invalid", "druh musí být movie nebo show")
	return nil, nil, false
}

// PUT|DELETE /sceniter/watchlist/{kind}/{id}
func (h *Handler) SetWatchlist(w http.ResponseWriter, r *http.Request) {
	movieID, showID, ok := titleRef(w, r)
	if !ok {
		return
	}
	err := h.Store.SetWatchlist(r.Context(), userID(r), movieID, showID, r.Method == http.MethodPut)
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PUT /sceniter/ratings/{kind}/{id}  {"rating": 1–10 | null}
func (h *Handler) SetRating(w http.ResponseWriter, r *http.Request) {
	movieID, showID, ok := titleRef(w, r)
	if !ok {
		return
	}
	var req struct {
		Rating *int `json:"rating"`
	}
	if err := readJSON(r, &req); err != nil || (req.Rating != nil && (*req.Rating < 1 || *req.Rating > 10)) {
		writeError(w, http.StatusBadRequest, "validation.invalid", "hodnocení musí být 1–10 nebo null")
		return
	}
	if writeStoreError(w, h.Store.SetRating(r.Context(), userID(r), movieID, showID, req.Rating), "sceniter.not_found") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PUT /sceniter/aspect/{kind}/{id}  {"aspect_ratio": "4:3" | "16:9" | null}
// – ruční poměr stran titulu pro přehrávač (soubor bývá chybně označený).
// Platí jen pro přihlášeného uživatele; null jeho volbu smaže a platí zase
// sdílená výchozí hodnota titulu.
func (h *Handler) SetAspectRatio(w http.ResponseWriter, r *http.Request) {
	movieID, showID, ok := titleRef(w, r)
	if !ok {
		return
	}
	var req struct {
		AspectRatio *string `json:"aspect_ratio"`
	}
	if err := readJSON(r, &req); err != nil || (req.AspectRatio != nil && !model.ValidAspectRatio(*req.AspectRatio)) {
		writeError(w, http.StatusBadRequest, "validation.invalid", "poměr stran musí být 4:3, 16:9 nebo null")
		return
	}
	if writeStoreError(w, h.Store.SetAspectRatio(r.Context(), userID(r), movieID, showID, req.AspectRatio), "sceniter.not_found") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- úpravy a párování (editor) ----

// PATCH /sceniter/movies/{id}, /sceniter/shows/{id}
func (h *Handler) PatchTitle(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	var p storage.TitlePatch
	if err := readJSON(r, &p); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid_body", "neplatný formát požadavku")
		return
	}
	if p.Title != nil && strings.TrimSpace(*p.Title) == "" {
		writeError(w, http.StatusBadRequest, "validation.invalid", "název nesmí být prázdný")
		return
	}
	kind := kindFromPath(r)
	if writeStoreError(w, h.Store.PatchTitle(r.Context(), kind, id, p), kind+".not_found") {
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditEdit, TargetType: kind, TargetID: id.String(), Details: p})
	w.WriteHeader(http.StatusNoContent)
}

// PUT /sceniter/{movies|shows}/{id}/images/{poster|backdrop}  (editor+)
//
// Tělo je samotný obrázek (JPEG, PNG, WebP, GIF, BMP); typ se pozná podle
// obsahu. Ruční obrázek obnova metadat nepřepíše.
func (h *Handler) UploadTitleImage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	image, ok := storage.ParseImageKind(chi.URLParam(r, "image"))
	if !ok {
		writeError(w, http.StatusNotFound, "image.not_found", "neznámý druh obrázku")
		return
	}
	data, ok := httpx.ReadImageBody(w, r)
	if !ok {
		return
	}
	kind := kindFromPath(r)
	err := h.Images.Upload(r.Context(), kind, id, image, data)
	switch {
	case errors.Is(err, service.ErrNotImage):
		writeError(w, http.StatusBadRequest, "image.unsupported", "soubor není podporovaný obrázek")
		return
	case errors.Is(err, storage.ErrNotFound):
		writeError(w, http.StatusNotFound, kind+".not_found", "nenalezeno")
		return
	case err != nil:
		slog.Error("sceniter: uložení obrázku", "err", err)
		writeError(w, http.StatusInternalServerError, "image.save_failed", "obrázek se nepodařilo uložit")
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{
		Action: AuditEdit, TargetType: kind, TargetID: id.String(),
		Details: map[string]string{"image": string(image), "action": "upload"},
	})
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /sceniter/{movies|shows}/{id}/images/{poster|backdrop}  (editor+)
//
// Odebere ruční obrázek; obrázek ze zdroje metadat se vrátí, pokud zůstal na disku.
func (h *Handler) RemoveTitleImage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	image, ok := storage.ParseImageKind(chi.URLParam(r, "image"))
	if !ok {
		writeError(w, http.StatusNotFound, "image.not_found", "neznámý druh obrázku")
		return
	}
	kind := kindFromPath(r)
	if writeStoreError(w, h.Images.Remove(r.Context(), kind, id, image), kind+".not_found") {
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{
		Action: AuditEdit, TargetType: kind, TargetID: id.String(),
		Details: map[string]string{"image": string(image), "action": "remove"},
	})
	w.WriteHeader(http.StatusNoContent)
}

// GET /sceniter/metadata/search?kind=movie|show&q=&year=&provider=&language=&title=<id>
//
// Zdroj a jazyk, které klient neuvede, se vezmou z knihovny titulu (title);
// bez titulu je výchozí zdroj první nainstalovaný, který druh umí.
func (h *Handler) MetadataSearch(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	q := strings.TrimSpace(query.Get("q"))
	if q == "" {
		writeError(w, http.StatusBadRequest, "validation.invalid", "chybí dotaz")
		return
	}
	kind := query.Get("kind")
	if kind != model.KindShow {
		kind = model.KindMovie
	}
	year := 0
	if y := intQuery(r, "year"); y != nil {
		year = *y
	}
	provider, lang := query.Get("provider"), query.Get("language")
	if t := query.Get("title"); t != "" && (provider == "" || lang == "") {
		if id, err := uuid.Parse(t); err == nil {
			if lib, err := h.Matcher.LibraryOf(r.Context(), kind, id); err == nil {
				if provider == "" && lib.Provider != nil {
					provider = *lib.Provider
				}
				if lang == "" {
					lang = lib.Language
				}
			}
		}
	}
	if provider == "" {
		for _, p := range h.metadataProviders() {
			if contains(p.Kinds, kind) {
				provider = p.Name
				break
			}
		}
	}
	res, err := h.Matcher.Search(r.Context(), provider, kind, lang, q, year)
	if h.writeMetadataError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"provider": provider, "results": res})
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func (h *Handler) writeMetadataError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, service.ErrMetadataDisabled), errors.Is(err, plugin.ErrUnknownPlugin),
		errors.Is(err, plugin.ErrUnsupported):
		writeError(w, http.StatusServiceUnavailable, "sceniter.metadata_disabled", "zdroj metadat není nastaven nebo nainstalován")
	case plugin.IsNotFound(err):
		writeError(w, http.StatusNotFound, "sceniter.metadata_not_found", "titul u zdroje nenalezen")
	case plugin.IsRateLimited(err):
		slog.Warn("zdroj metadat odmítá požadavky", "err", err)
		writeError(w, http.StatusTooManyRequests, "sceniter.metadata_rate_limited", "zdroj metadat dočasně odmítá požadavky")
	case errors.Is(err, storage.ErrConflict):
		writeError(w, http.StatusConflict, "sceniter.metadata_conflict", err.Error())
	default:
		// Detail (adresa, výstup pluginu) jen do logu – klientovi obecná hláška.
		slog.Warn("zdroj metadat selhal", "err", err)
		writeError(w, http.StatusBadGateway, "sceniter.metadata_failed", "zdroj metadat neodpovídá")
	}
	return true
}

// PUT /sceniter/movies/{id}/match, /sceniter/shows/{id}/match  {"provider": "tmdb", "id": "603"}
func (h *Handler) Match(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		Provider string `json:"provider"`
		ID       string `json:"id"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.Provider) == "" || strings.TrimSpace(req.ID) == "" {
		writeError(w, http.StatusBadRequest, "validation.invalid", "chybí provider nebo id")
		return
	}
	kind := kindFromPath(r)
	result := id
	var err error
	if kind == model.KindShow {
		err = h.Matcher.MatchShow(r.Context(), id, req.Provider, req.ID, model.MatchManual)
	} else {
		result, err = h.Matcher.MatchMovie(r.Context(), id, req.Provider, req.ID, model.MatchManual)
	}
	if errors.Is(err, storage.ErrNotFound) {
		writeError(w, http.StatusNotFound, kind+".not_found", "nenalezeno")
		return
	}
	if h.writeMetadataError(w, err) {
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditMatch, TargetType: kind,
		TargetID: result.String(), Details: map[string]string{"provider": req.Provider, "id": req.ID}})
	writeJSON(w, http.StatusOK, map[string]string{"id": result.String()})
}

// DELETE /sceniter/movies/{id}/match – zruší spárování.
func (h *Handler) Unmatch(w http.ResponseWriter, r *http.Request) {
	h.setMatchState(w, r, model.MatchUnmatched, AuditUnmatch)
}

// PUT /sceniter/movies/{id}/ignore – titul se nebude párovat automaticky.
func (h *Handler) Ignore(w http.ResponseWriter, r *http.Request) {
	h.setMatchState(w, r, model.MatchIgnored, AuditUnmatch)
}

// POST /sceniter/media/{id}/detach – oddělí soubor od filmu, se kterým se
// chybně sloučil, do samostatného nespárovaného filmu.
func (h *Handler) DetachFile(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	movieID, err := h.Scanner.DetachFile(r.Context(), id)
	if errors.Is(err, scanner.ErrPrimaryFile) {
		writeError(w, http.StatusConflict, "media.primary_file", err.Error())
		return
	}
	if writeStoreError(w, err, "media.not_found") {
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditDetach, TargetType: model.KindMovie,
		TargetID: movieID.String(), Details: map[string]string{"media_id": id.String()}})
	writeJSON(w, http.StatusOK, map[string]string{"movie_id": movieID.String()})
}

func (h *Handler) setMatchState(w http.ResponseWriter, r *http.Request, state, action string) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	kind := kindFromPath(r)
	if writeStoreError(w, h.Store.SetMatchState(r.Context(), kind, id, state), kind+".not_found") {
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: action, TargetType: kind,
		TargetID: id.String(), Details: map[string]string{"state": state}})
	w.WriteHeader(http.StatusNoContent)
}

// ---- administrace ----

// GET /sceniter/admin/scanner
func (h *Handler) ScannerStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.Scanner.Status())
}

// POST /sceniter/admin/scanner/rescan
func (h *Handler) Rescan(w http.ResponseWriter, r *http.Request) {
	if err := h.Scanner.Rescan(); errors.Is(err, scanner.ErrScanRunning) {
		writeError(w, http.StatusConflict, "scanner.running", "kontrola knihovny už běží")
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditRescan, TargetType: auditTargetLib})
	writeJSON(w, http.StatusAccepted, h.Scanner.Status())
}

// POST /sceniter/admin/scanner/reprobe
//
// Spustí na pozadí znovuprozkoumání souborů se staršími údaji z ffprobe
// (probíhá samo i po každém průchodu knihovnou). Průběh je ve stavu
// scanneru (reprobe).
func (h *Handler) Reprobe(w http.ResponseWriter, r *http.Request) {
	switch err := h.Scanner.Reprobe(); {
	case errors.Is(err, scanner.ErrReprobeRunning):
		writeError(w, http.StatusConflict, "scanner.reprobe_running", "znovuprozkoumání už běží")
		return
	case errors.Is(err, scanner.ErrNoFFprobe):
		writeError(w, http.StatusServiceUnavailable, "scanner.no_ffprobe", "na serveru chybí ffprobe")
		return
	case err != nil:
		writeError(w, http.StatusInternalServerError, "common.load_failed", "chyba při načítání")
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditReprobe, TargetType: auditTargetLib})
	writeJSON(w, http.StatusAccepted, h.Scanner.Status())
}

// POST /sceniter/admin/scanner/reprobe/cancel – zastaví znovuprozkoumání
// po rozpracovaném souboru (do dalšího ručního spuštění se samo nespustí).
func (h *Handler) CancelReprobe(w http.ResponseWriter, r *http.Request) {
	h.Scanner.CancelReprobe()
	writeJSON(w, http.StatusOK, h.Scanner.Status())
}

// POST /sceniter/admin/metadata/match-all – spustí automatické párování.
func (h *Handler) MatchAll(w http.ResponseWriter, r *http.Request) {
	if !h.Matcher.Enabled() {
		writeError(w, http.StatusServiceUnavailable, "sceniter.metadata_disabled", "není nainstalovaný žádný zdroj metadat")
		return
	}
	h.Matcher.KickAll()
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "started"})
}

// GET /sceniter/admin/metadata/match – průběh automatického párování.
func (h *Handler) MatchStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, h.Matcher.MatchStatusNow())
}

// GET /sceniter/admin/library/unmatched?kind=movie|show&attempted=1|0&limit=&offset=
//
// Stránka nespárovaných titulů jednoho druhu. attempted=1 jsou tituly, pro
// které žádný zdroj nenašel jistou shodu, attempted=0 ty, na které párování
// ještě nedošlo; bez parametru obojí.
func (h *Handler) Unmatched(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var attempted *bool
	switch q.Get("attempted") {
	case "1":
		v := true
		attempted = &v
	case "0":
		v := false
		attempted = &v
	}
	page := listPage(r)
	switch q.Get("kind") {
	case "show":
		h.writeShowPage(w, r, storage.ShowFilter{MatchState: model.MatchUnmatched, Attempted: attempted}, page)
	case "movie", "":
		h.writeMoviePage(w, r, storage.MovieFilter{MatchState: model.MatchUnmatched, Attempted: attempted}, page)
	default:
		writeError(w, http.StatusBadRequest, "validation.invalid", "kind musí být movie nebo show")
	}
}

// GET /sceniter/admin/library/show-issues
func (h *Handler) ShowIssues(w http.ResponseWriter, r *http.Request) {
	items, err := h.Library.ShowIssues(r.Context())
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// DELETE /sceniter/media/{id} – přesune soubor do koše knihovny (.trash)
// a odebere ho z knihovny.
func (h *Handler) TrashFile(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	dest, err := h.Scanner.TrashFile(r.Context(), id)
	switch {
	case errors.Is(err, scanner.ErrLastFile):
		writeError(w, http.StatusConflict, "media.last_file", err.Error())
		return
	case errors.Is(err, scanner.ErrRenumberInvalid):
		writeError(w, http.StatusBadRequest, "media.not_found", err.Error())
		return
	case writeStoreError(w, err, "media.not_found"):
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditTrash, TargetType: "media",
		TargetID: id.String(), Details: map[string]string{"trash_path": dest}})
	writeJSON(w, http.StatusOK, map[string]string{"trash_path": dest})
}

// GET /sceniter/admin/trash – koše knihoven s videi.
func (h *Handler) ListTrash(w http.ResponseWriter, r *http.Request) {
	items, err := h.Scanner.ListTrash(r.Context())
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// trashRequest čte {"path": …} nebo {"library": …} pro akce koše.
func trashRequest(w http.ResponseWriter, r *http.Request) (path, library string, ok bool) {
	var req struct {
		Path    string `json:"path"`
		Library string `json:"library"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid_body", "neplatný formát požadavku")
		return "", "", false
	}
	return req.Path, req.Library, true
}

// writeTrashError odpoví na chyby akcí koše; vrací true, pokud odpověděl.
func writeTrashError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, scanner.ErrTrashPath):
		writeError(w, http.StatusBadRequest, "trash.invalid_path", err.Error())
	case errors.Is(err, scanner.ErrRenameConflict):
		writeError(w, http.StatusConflict, "trash.restore_conflict", err.Error())
	default:
		return writeStoreError(w, err, "trash.not_found")
	}
	return true
}

// POST /sceniter/admin/trash/restore {path} – vrátí video z koše na původní místo.
func (h *Handler) RestoreTrash(w http.ResponseWriter, r *http.Request) {
	p, _, ok := trashRequest(w, r)
	if !ok {
		return
	}
	dest, err := h.Scanner.RestoreTrash(r.Context(), p)
	if writeTrashError(w, err) {
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditRestore, TargetType: "media",
		Details: map[string]string{"from": p, "to": dest}})
	writeJSON(w, http.StatusOK, map[string]string{"path": dest})
}

// POST /sceniter/admin/trash/delete {path} – trvale smaže video z koše.
func (h *Handler) DeleteTrash(w http.ResponseWriter, r *http.Request) {
	p, _, ok := trashRequest(w, r)
	if !ok {
		return
	}
	if writeTrashError(w, h.Scanner.DeleteTrash(r.Context(), p)) {
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditPurge, TargetType: "media",
		Details: map[string]string{"path": p}})
	w.WriteHeader(http.StatusNoContent)
}

// POST /sceniter/admin/trash/empty {library} – vysype koš knihovny (složka knihovny).
func (h *Handler) EmptyTrash(w http.ResponseWriter, r *http.Request) {
	_, lib, ok := trashRequest(w, r)
	if !ok {
		return
	}
	freed, err := h.Scanner.EmptyTrash(r.Context(), lib)
	if writeTrashError(w, err) {
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditEmpty, TargetType: "library",
		Details: map[string]string{"library": lib, "bytes": strconv.FormatInt(freed, 10)}})
	writeJSON(w, http.StatusOK, map[string]int64{"freed_bytes": freed})
}

// GET /sceniter/admin/library/movie-issues
func (h *Handler) MovieIssues(w http.ResponseWriter, r *http.Request) {
	items, err := h.Library.MovieIssues(r.Context())
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// GET /sceniter/shows/{id}/folders – složky seriálu se soubory dílů (editor číslování).
func (h *Handler) ShowFolders(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	items, err := h.Library.ShowFolders(r.Context(), id)
	if writeStoreError(w, err, "show.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

// POST /sceniter/shows/{id}/renumber – přečísluje soubory jedné složky
// seriálu: každý dostane zadaný díl a název souboru "SxxEyy". S dry_run jen
// vrátí plán přejmenování.
func (h *Handler) Renumber(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	var req struct {
		Dir    string `json:"dir"`
		Season int    `json:"season"`
		DryRun bool   `json:"dry_run"`
		Files  []struct {
			MediaID uuid.UUID `json:"media_id"`
			Episode int       `json:"episode"`
		} `json:"files"`
	}
	if err := readJSON(r, &req); err != nil || len(req.Files) == 0 || len(req.Files) > 1000 {
		writeError(w, http.StatusBadRequest, "request.invalid_body", "neplatný formát požadavku")
		return
	}
	files := make([]scanner.RenumberFile, 0, len(req.Files))
	for _, f := range req.Files {
		files = append(files, scanner.RenumberFile{MediaID: f.MediaID, Episode: f.Episode})
	}
	var (
		plan *scanner.RenumberPlan
		err  error
	)
	if req.DryRun {
		plan, err = h.Scanner.PlanRenumber(r.Context(), id, req.Dir, req.Season, files)
	} else {
		plan, err = h.Scanner.Renumber(r.Context(), id, req.Dir, req.Season, files)
	}
	switch {
	case errors.Is(err, scanner.ErrRenameConflict):
		writeError(w, http.StatusConflict, "media.rename_conflict", err.Error())
		return
	case errors.Is(err, scanner.ErrRenumberInvalid):
		writeError(w, http.StatusBadRequest, "renumber.invalid", err.Error())
		return
	case writeStoreError(w, err, "show.not_found"):
		return
	}
	if !req.DryRun {
		h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditRenumber, TargetType: model.KindShow,
			TargetID: id.String(), Details: map[string]string{"dir": req.Dir, "files": strconv.Itoa(len(plan.Files))}})
	}
	writeJSON(w, http.StatusOK, plan)
}

// GET /sceniter/admin/stats
func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	st, err := h.Store.Stats(r.Context())
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"library":    st,
		"scanner":    h.Scanner.Status(),
		"transcodes": len(h.HLS.List()),
		"metadata":   h.Matcher.Enabled(),
	})
}

// GET /sceniter/admin/resources
func (h *Handler) ResourceHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	var midnight time.Time
	q := r.URL.Query()
	if raw := q.Get("midnight"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeError(w, http.StatusBadRequest, "validation.invalid", "neplatný začátek dne")
			return
		}
		midnight = time.UnixMilli(n)
	}
	history, err := h.Resources.History(r.Context(), q.Get("period"), midnight)
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, history)
}

// transcodeRow je převod v administraci i s tím, kdo a co převádí.
type transcodeRow struct {
	stream.SessionInfo
	User  *service.WatchingUser `json:"user,omitempty"`
	Title *storage.MediaTitle   `json:"title,omitempty"`
}

// GET /sceniter/admin/transcode
//
// Jména a tituly jsou doplněk: když se nenačtou, výpis převodů (a tlačítko
// Ukončit) funguje dál jen s ID.
func (h *Handler) TranscodeSessions(w http.ResponseWriter, r *http.Request) {
	sessions := h.HLS.List()
	rows := make([]transcodeRow, len(sessions))
	ids := make([]uuid.UUID, 0, len(sessions))
	for i, s := range sessions {
		rows[i].SessionInfo = s
		ids = append(ids, s.MediaID)
	}
	if len(sessions) > 0 {
		titles, err := h.Store.MediaTitles(r.Context(), ids)
		if err != nil {
			slog.Warn("sceniter: tituly převodů", "err", err)
		}
		var users map[uuid.UUID]service.WatchingUser
		if h.Watching != nil {
			if users, err = h.Watching.Users(r.Context()); err != nil {
				slog.Warn("sceniter: uživatelé převodů", "err", err)
			}
		}
		for i := range rows {
			if t, ok := titles[rows[i].MediaID]; ok {
				rows[i].Title = &t
			}
			if u, ok := users[rows[i].UserID]; ok {
				rows[i].User = &u
			}
		}
	}
	writeJSON(w, http.StatusOK, rows)
}

// DELETE /sceniter/admin/transcode/{session}
func (h *Handler) StopTranscode(w http.ResponseWriter, r *http.Request) {
	if !h.HLS.Stop(chi.URLParam(r, "session")) {
		writeError(w, http.StatusNotFound, "transcode.not_found", "převod neexistuje")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
