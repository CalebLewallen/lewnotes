package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestPrefsDefaultsAndUpdates(t *testing.T) {
	env := newTestEnv(t, 5)
	client := env.anon()
	client.setup(t)

	rec := client.do(http.MethodGet, "/api/v1/prefs", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get prefs = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response prefsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Theme != "system" {
		t.Errorf("default theme = %q, want system", response.Theme)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}

	lastTheme := ""
	for _, theme := range []string{"light", "dark", "solarized-light", "solarized-dark", "paper"} {
		rec = client.do(http.MethodPatch, "/api/v1/prefs", `{"theme":"`+theme+`"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("patch prefs %q = %d, body = %s", theme, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response.Theme != theme {
			t.Errorf("patched theme = %q, want %q", response.Theme, theme)
		}

		rec = client.do(http.MethodGet, "/api/v1/prefs", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("get prefs after patch %q = %d", theme, rec.Code)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if response.Theme != theme {
			t.Errorf("stored theme = %q, want %q", response.Theme, theme)
		}
		lastTheme = theme
	}

	for _, body := range []string{`{"theme":"neon"}`, `{"theme":""}`, `{}`, `not json`} {
		rec = client.do(http.MethodPatch, "/api/v1/prefs", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("patch prefs %q = %d, want 400", body, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
			t.Errorf("patch prefs %q content type = %q", body, ct)
		}
	}

	rec = client.do(http.MethodGet, "/api/v1/prefs", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get prefs after invalid patches = %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Theme != lastTheme {
		t.Errorf("theme after invalid patches = %q, want %q", response.Theme, lastTheme)
	}
}
