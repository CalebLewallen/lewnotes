package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func newTestRouter() http.Handler {
	return NewRouter(Options{Version: "test-1", Started: time.Now().Add(-time.Second)})
}

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content type = %q, want application/json", ct)
	}

	var body healthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if !body.OK || body.Version != "test-1" {
		t.Fatalf("body = %+v, want ok=true version=test-1", body)
	}
	if body.UptimeSeconds < 0 {
		t.Fatalf("uptime = %v, want >= 0", body.UptimeSeconds)
	}
	if body.Compatibility.APIVersion != 1 || body.Compatibility.MinCLIVersion == "" {
		t.Fatalf("compatibility = %+v, want api_version 1 and a min_cli_version", body.Compatibility)
	}
}

func TestHealthReportsCompatibilityOverrides(t *testing.T) {
	handler := NewRouter(Options{
		Version:         "0.3.0",
		MinCLIVersion:   "0.3.0",
		BreakingChanges: []string{"0.3.0: removed legacy notes search"},
		Started:         time.Now(),
	})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))

	var body healthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Compatibility.MinCLIVersion != "0.3.0" {
		t.Errorf("min_cli_version = %q, want 0.3.0", body.Compatibility.MinCLIVersion)
	}
	if len(body.Compatibility.BreakingChanges) != 1 || body.Compatibility.BreakingChanges[0] != "0.3.0: removed legacy notes search" {
		t.Errorf("breaking_changes = %v", body.Compatibility.BreakingChanges)
	}
}

func TestUnknownClientRouteServesSPA(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/no-such-page", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 SPA shell", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("content type = %q, want text/html", ct)
	}
	if !strings.Contains(rec.Body.String(), "<!doctype html>") {
		t.Fatal("response did not look like the SPA shell")
	}
}

func TestWebCanBeDisabled(t *testing.T) {
	handler := NewRouter(Options{Version: "test-1", Started: time.Now(), DisableWeb: true})

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET / with web disabled = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Errorf("content type = %q, want application/problem+json", ct)
	}

	health := httptest.NewRecorder()
	handler.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/api/v1/health", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/health with web disabled = %d, want 200", health.Code)
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	newTestRouter().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q, want DENY", got)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"default-src 'self'", "frame-ancestors 'none'", "object-src 'none'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("Content-Security-Policy %q missing %q", csp, want)
		}
	}
}

func TestUnknownAPIRouteRequiresAuth(t *testing.T) {
	env := newTestEnv(t, 5)
	rec := env.anon().do(http.MethodGet, "/api/v1/nope", "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 so route probing cannot bypass auth", rec.Code)
	}
}
