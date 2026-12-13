package handler_test

import (
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"mediater/internal/sceniter/handler"
	"mediater/internal/sceniter/scanner"
	"mediater/internal/sceniter/service"
)

// Fronta převodů zapisuje do knihovny – smí ji ovládat jen správce.
func TestOptimizationQueueRequiresAdmin(t *testing.T) {
	e := newAspectEnv(t)
	ctx := t.Context()
	r := chi.NewRouter()
	handler.New(handler.Deps{
		Auth: e.auth, Store: e.store, Scanner: scanner.New(t.TempDir(), e.store),
		Optimize: service.NewOptimization(e.store),
	}).Routes(r)
	e.router = r

	job := uuid.New().String()
	requests := []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, "/admin/optimization/jobs", nil},
		{http.MethodPost, "/admin/optimization/jobs", map[string]any{"all": true}},
		{http.MethodPost, "/admin/optimization/jobs/" + job + "/cancel", nil},
		{http.MethodPost, "/admin/optimization/jobs/" + job + "/delete_original", nil},
		{http.MethodGet, "/admin/optimization/originals", nil},
		{http.MethodPost, "/admin/optimization/jobs/" + job + "/force", nil},
		{http.MethodPut, "/admin/optimization/settings", map[string]any{"enabled": true, "window_start": "00:00", "window_end": "06:00"}},
		{http.MethodPost, "/admin/optimization/jobs/clear", nil},
		{http.MethodPost, "/admin/optimization/jobs/bulk", map[string]any{"action": "cancel", "job_ids": []string{job}}},
		{http.MethodPost, "/admin/optimization/jobs/bulk/cancel", nil},
	}
	viewer := e.login(t, "divak@example.com")
	for _, rq := range requests {
		if rec := e.do(t, rq.method, rq.path, viewer, rq.body); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s bez role správce: %d", rq.method, rq.path, rec.Code)
		}
	}

	if _, err := e.users.Create(ctx, "Admin", "admin@example.com", "", "tajneheslo", "admin"); err != nil {
		t.Fatal(err)
	}
	_, admin, err := e.auth.Login(ctx, "admin@example.com", "tajneheslo")
	if err != nil {
		t.Fatal(err)
	}
	// Bez videoknihovny fronta neběží; analýza ano.
	if rec := e.do(t, http.MethodGet, "/admin/optimization/jobs", admin, nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("fronta bez knihovny: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.do(t, http.MethodGet, "/admin/optimization", admin, nil); rec.Code != http.StatusOK {
		t.Fatalf("analýza: %d %s", rec.Code, rec.Body.String())
	}
}
