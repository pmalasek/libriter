package handler

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	coreservice "mediater/internal/core/service"
	"mediater/internal/sceniter/optimize"
	"mediater/internal/sceniter/scanner"
	"mediater/internal/sceniter/service"
)

// Audit zásahů optimalizace.
const (
	AuditOptimizeProfile = "sceniter.optimize_profile"
	AuditOptimizeEnqueue = "sceniter.optimize_enqueue"
	AuditOptimizeJob     = "sceniter.optimize_job"
	AuditOptimizeQueue   = "sceniter.optimize_queue"
	AuditOptimizeClear   = "sceniter.optimize_clear"
	AuditOptimizeBulk    = "sceniter.optimize_bulk"
	auditTargetJob       = "sceniter_optimize_job"
)

// writeOptimizeError odpoví na chybu fronty převodů; false = žádná chyba.
func writeOptimizeError(w http.ResponseWriter, err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, service.ErrQueueUnavailable):
		writeError(w, http.StatusServiceUnavailable, "optimize.unavailable", err.Error())
	case errors.Is(err, service.ErrBulkRunning):
		writeError(w, http.StatusConflict, "optimize.bulk_running", err.Error())
	case errors.Is(err, service.ErrJobState):
		writeError(w, http.StatusConflict, "optimize.state", err.Error())
	case errors.Is(err, scanner.ErrSourceChanged), errors.Is(err, scanner.ErrTargetExists),
		errors.Is(err, scanner.ErrNotWritable), errors.Is(err, scanner.ErrUnclear):
		writeError(w, http.StatusConflict, "optimize.files", err.Error())
	default:
		return writeStoreError(w, err, "optimize.not_found")
	}
	return true
}

// optimizeQuery přečte filtry seznamu Optimalizace z URL.
func optimizeQuery(v url.Values) (service.OptimizeQuery, error) {
	q := service.OptimizeQuery{
		Goal: optimize.Goal(v.Get("goal")), Kind: v.Get("kind"), Action: v.Get("action"),
		Operation: v.Get("operation"), Codec: v.Get("codec"), Client: v.Get("client"),
		Priority: v.Get("priority"), Search: v.Get("q"),
	}
	for key, dst := range map[string]**uuid.UUID{"library": &q.LibraryID, "show": &q.ShowID} {
		if raw := v.Get(key); raw != "" {
			id, err := uuid.Parse(raw)
			if err != nil {
				return q, err
			}
			*dst = &id
		}
	}
	for key, dst := range map[string]*int{"min_height": &q.MinHeight, "max_height": &q.MaxHeight, "page": &q.Page, "per_page": &q.PerPage} {
		if raw := v.Get(key); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				return q, strconv.ErrSyntax
			}
			*dst = n
		}
	}
	if raw := v.Get("surround"); raw != "" {
		b := raw == "1" || raw == "true"
		q.Surround = &b
	}
	return q, nil
}

// GET /sceniter/admin/optimization  (admin)
//
// Soubory s doporučením převodu do cílového formátu. Jen čtení – nic se
// nespouští. Filtry: goal, library, show, kind, action, operation, codec,
// min_height, max_height, surround, client, priority, q, page, per_page.
func (h *Handler) OptimizationList(w http.ResponseWriter, r *http.Request) {
	q, err := optimizeQuery(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation.invalid", "neplatný filtr")
		return
	}
	list, err := h.Optimize.List(r.Context(), q)
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// GET /sceniter/admin/optimization/profiles  (admin)
func (h *Handler) OptimizationProfiles(w http.ResponseWriter, r *http.Request) {
	profiles, err := h.Optimize.ListProfiles(r.Context())
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	writeJSON(w, http.StatusOK, profiles)
}

// PUT /sceniter/admin/optimization/profiles  (admin)
//
// {kind, library_id?, show_id?, profile} uloží přepis profilu; profile null
// ho smaže. Změna profilu žádný převod nespustí.
func (h *Handler) SaveOptimizationProfile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind      string            `json:"kind"`
		LibraryID *uuid.UUID        `json:"library_id"`
		ShowID    *uuid.UUID        `json:"show_id"`
		Profile   *optimize.Profile `json:"profile"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid_body", "neplatný formát požadavku")
		return
	}
	err := h.Optimize.SaveProfile(r.Context(), req.Kind, req.LibraryID, req.ShowID, req.Profile)
	if writeStoreError(w, err, "sceniter.not_found") {
		return
	}
	target := req.Kind
	switch {
	case req.ShowID != nil:
		target = req.ShowID.String()
	case req.LibraryID != nil:
		target = req.LibraryID.String()
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditOptimizeProfile,
		TargetType: auditTargetLib, TargetID: target, Details: req})
	slog.Info("sceniter: profil optimalizace", "kind", req.Kind, "target", target, "smazán", req.Profile == nil)
	w.WriteHeader(http.StatusNoContent)
}

// pageQuery přečte page a per_page z URL (chybné hodnoty = výchozí).
func pageQuery(v url.Values) (page, perPage int) {
	page, _ = strconv.Atoi(v.Get("page"))
	perPage, _ = strconv.Atoi(v.Get("per_page"))
	return page, perPage
}

// GET /sceniter/admin/optimization/jobs?state=queued,running&q=&page=&per_page=  (admin)
//
// Stránka fronty převodů (bez plánů a profilů), stav fronty (okno, důvod
// čekání), počty podle stavu a odhad zbývající doby.
func (h *Handler) OptimizationJobs(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	q := service.JobsQuery{Search: strings.TrimSpace(v.Get("q"))}
	if raw := v.Get("state"); raw != "" {
		q.States = strings.Split(raw, ",")
	}
	q.Page, q.PerPage = pageQuery(v)
	res, err := h.Optimize.Jobs(r.Context(), q)
	if writeOptimizeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// GET /sceniter/admin/optimization/shows?<filtry seznamu>  (admin)
//
// Doporučení seskupená podle seriálu (počet dílů, velikost, součet skóre).
func (h *Handler) OptimizationShows(w http.ResponseWriter, r *http.Request) {
	q, err := optimizeQuery(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, "optimize.query", "neplatný filtr")
		return
	}
	res, err := h.Optimize.Shows(r.Context(), q)
	if writeOptimizeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// POST /sceniter/admin/optimization/jobs?<filtry seznamu>  (admin)
//
// {media_ids: [...]} zařadí vybrané soubory, {all: true} všechny výsledky
// filtru z URL (stejné parametry jako GET /admin/optimization). Plán a
// profil se uloží platné teď; převod běží podle rozvrhu se zapnutou frontou
// (nastavení v administraci), vynucená úloha kdykoli. accept_loss: true
// zařadí i soubory k ruční kontrole s plánem „Převést i tak“.
func (h *Handler) EnqueueOptimization(w http.ResponseWriter, r *http.Request) {
	q, err := optimizeQuery(r.URL.Query())
	if err != nil {
		writeError(w, http.StatusBadRequest, "validation.invalid", "neplatný filtr")
		return
	}
	var req service.EnqueueRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid_body", "neplatný formát požadavku")
		return
	}
	res, err := h.Optimize.Enqueue(r.Context(), q, req, userID(r))
	if writeOptimizeError(w, err) {
		return
	}
	details := map[string]any{"queued": res.Queued, "skipped": res.Skipped, "all": req.All, "media_ids": len(req.MediaIDs),
		"accept_loss": req.AcceptLoss}
	if req.All {
		details["filter"] = r.URL.RawQuery
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditOptimizeEnqueue,
		TargetType: auditTargetJob, TargetID: "queue", Details: details})
	slog.Info("sceniter: soubory zařazeny k převodu", "počet", res.Queued, "přeskočeno", res.Skipped)
	writeJSON(w, http.StatusOK, res)
}

// POST /sceniter/admin/optimization/jobs/{id}/{action}  (admin)
//
// action: pause | resume | cancel | retry | restore (originál zpět na
// místo) | delete_original (smazat originál z .originals – nevratné).
func (h *Handler) OptimizationJobAction(w http.ResponseWriter, r *http.Request) {
	id, ok := parseUUID(w, r, "id")
	if !ok {
		return
	}
	action := chi.URLParam(r, "action")
	if writeOptimizeError(w, h.Optimize.JobAction(r.Context(), id, action)) {
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditOptimizeJob,
		TargetType: auditTargetJob, TargetID: id.String(), Details: map[string]string{"action": action}})
	slog.Info("sceniter: úloha převodu", "job", id, "akce", action)
	w.WriteHeader(http.StatusNoContent)
}

// PUT /sceniter/admin/optimization/settings  (admin)
//
// {enabled, days: [{on, start: "HH:MM", end: "HH:MM"} ×7, od pondělí]} –
// zapnutí fronty převodů a okna podle dne v týdnu. Platí hned, bez restartu.
func (h *Handler) SaveOptimizationSettings(w http.ResponseWriter, r *http.Request) {
	var req service.QueueSettings
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid_body", "neplatný formát požadavku")
		return
	}
	out, err := h.Optimize.SaveQueueSettings(r.Context(), req)
	if writeOptimizeError(w, err) {
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditOptimizeQueue,
		TargetType: auditTargetJob, TargetID: "queue", Details: out})
	slog.Info("sceniter: nastavení fronty převodů", "zapnuta", out.Enabled, "dny", out.Days)
	writeJSON(w, http.StatusOK, out)
}

// POST /sceniter/admin/optimization/jobs/clear  (admin)
//
// Smaže z fronty dokončené úlohy: zrušené, chybné, obnovené a hotové, jejichž
// originál už je smazaný. Hotové s originálem zůstanou (jde je obnovit).
func (h *Handler) ClearOptimizationJobs(w http.ResponseWriter, r *http.Request) {
	n, err := h.Optimize.ClearFinished(r.Context())
	if writeOptimizeError(w, err) {
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditOptimizeClear,
		TargetType: auditTargetJob, TargetID: "queue", Details: map[string]int{"removed": n}})
	slog.Info("sceniter: vyčištění fronty převodů", "smazáno", n)
	writeJSON(w, http.StatusOK, map[string]int{"removed": n})
}

// POST /sceniter/admin/optimization/jobs/bulk  (admin)
//
// {action, job_ids} nebo {action, filter: {state, q, originals}} spustí
// hromadnou akci na pozadí (restore, delete_original, cancel, pause, resume,
// retry, force) → 202 {total}. Průběh je ve stavu fronty (status.bulk);
// 409, když jiná dávka ještě běží.
func (h *Handler) BulkOptimizationJobs(w http.ResponseWriter, r *http.Request) {
	var req service.BulkRequest
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "request.invalid_body", "neplatný formát požadavku")
		return
	}
	res, err := h.Optimize.Bulk(r.Context(), req)
	if writeOptimizeError(w, err) {
		return
	}
	h.Audit.Record(r.Context(), userID(r), coreservice.AuditEvent{Action: AuditOptimizeBulk,
		TargetType: auditTargetJob, TargetID: req.Action,
		Details: map[string]any{"action": req.Action, "total": res.Total, "filter": req.Filter}})
	slog.Info("sceniter: hromadná akce fronty převodů", "akce", req.Action, "úloh", res.Total)
	writeJSON(w, http.StatusAccepted, res)
}

// POST /sceniter/admin/optimization/jobs/bulk/cancel  (admin)
//
// Zastaví hromadnou akci po rozpracované položce.
func (h *Handler) CancelBulkOptimization(w http.ResponseWriter, r *http.Request) {
	if writeOptimizeError(w, h.Optimize.CancelBulk()) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GET /sceniter/admin/optimization/originals?q=&page=&per_page=  (admin)
//
// Stránka originálů nahrazených převodem (v .originals), součty za celý
// filtr a volné místo na discích knihoven.
func (h *Handler) OptimizationOriginals(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	q := service.OriginalsQuery{Search: strings.TrimSpace(v.Get("q"))}
	q.Page, q.PerPage = pageQuery(v)
	res, err := h.Optimize.Originals(r.Context(), q)
	if writeOptimizeError(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, res)
}
