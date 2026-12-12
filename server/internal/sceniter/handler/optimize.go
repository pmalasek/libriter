package handler

import (
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"github.com/google/uuid"

	coreservice "mediater/internal/core/service"
	"mediater/internal/sceniter/optimize"
	"mediater/internal/sceniter/service"
)

// Audit zásahů optimalizace.
const (
	AuditOptimizeProfile = "sceniter.optimize_profile"
)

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
