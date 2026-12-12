package handler_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"mediater/internal/sceniter/handler"
	"mediater/internal/sceniter/scanner"
	"mediater/internal/sceniter/service"
)

func TestAdminResourcePeriods(t *testing.T) {
	e := newAspectEnv(t)
	ctx := t.Context()
	r := chi.NewRouter()
	handler.New(handler.Deps{
		Auth: e.auth, Scanner: scanner.New(t.TempDir(), e.store),
		Resources: service.NewResourceMonitor(ctx, e.store),
	}).Routes(r)
	e.router = r
	get := func(token, period string, want int) service.ResourceHistory {
		t.Helper()
		rec := e.do(t, http.MethodGet, "/admin/resources?period="+period, token, nil)
		if rec.Code != want {
			t.Fatalf("%s: %d %s", period, rec.Code, rec.Body.String())
		}
		var h service.ResourceHistory
		if want == http.StatusOK {
			if err := json.Unmarshal(rec.Body.Bytes(), &h); err != nil {
				t.Fatal(err)
			}
			if h.Samples == nil || h.To < h.From || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("historie: %+v", h)
			}
		}
		return h
	}
	get(e.login(t, "divak@example.com"), "live", http.StatusForbidden)
	if _, err := e.users.Create(ctx, "Admin", "admin@example.com", "", "tajneheslo", "admin"); err != nil {
		t.Fatal(err)
	}
	_, token, err := e.auth.Login(ctx, "admin@example.com", "tajneheslo")
	if err != nil {
		t.Fatal(err)
	}
	for period, step := range map[string]time.Duration{
		"live": 5 * time.Second, "today": 5 * time.Minute, "week": time.Hour, "month": 3 * time.Hour, "year": 24 * time.Hour,
	} {
		h := get(token, period, http.StatusOK)
		if h.Step != step.Milliseconds() {
			t.Errorf("%s: krok %d", period, h.Step)
		}
	}
	get(token, "other", http.StatusBadRequest)
	get(token, "today&midnight=invalid", http.StatusBadRequest)
}
