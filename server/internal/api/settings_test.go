package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestUpdateSettingsRenamesInstance(t *testing.T) {
	env := newTestEnv(t, 5)
	client := env.anon()
	client.setup(t)

	rec := client.do(http.MethodPatch, "/api/v1/settings", `{"public_url":"https://notes.example.com"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch public url = %d, body = %s", rec.Code, rec.Body.String())
	}
	var settings instanceSettingsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &settings); err != nil {
		t.Fatal(err)
	}
	if settings.PublicURL != "https://notes.example.com" || settings.Source != "settings" || settings.InstanceName != "home" {
		t.Fatalf("initial settings = %+v", settings)
	}

	rec = client.do(http.MethodPatch, "/api/v1/settings", `{"instance_name":"  Study Notes  "}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename instance = %d, body = %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &settings); err != nil {
		t.Fatal(err)
	}
	if settings.InstanceName != "Study Notes" {
		t.Errorf("renamed instance = %q, want Study Notes", settings.InstanceName)
	}
	if settings.PublicURL != "https://notes.example.com" || settings.Source != "settings" {
		t.Errorf("rename changed public URL settings: %+v", settings)
	}

	rec = client.do(http.MethodGet, "/api/v1/settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get settings = %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &settings); err != nil {
		t.Fatal(err)
	}
	if settings.InstanceName != "Study Notes" {
		t.Errorf("stored instance = %q, want Study Notes", settings.InstanceName)
	}

	rec = client.do(http.MethodGet, "/api/v1/auth/me", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("me = %d", rec.Code)
	}
	var me authResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if me.InstanceName != "Study Notes" {
		t.Errorf("me instance_name = %q, want Study Notes", me.InstanceName)
	}

	rec = client.do(http.MethodGet, "/api/v1/auth/status", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("auth status = %d", rec.Code)
	}
	var status authStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.InstanceName != "Study Notes" {
		t.Errorf("status instance_name = %q, want Study Notes", status.InstanceName)
	}

	rec = client.do(http.MethodGet, "/api/v1/meta", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("meta = %d", rec.Code)
	}
	var meta struct {
		InstanceName  string   `json:"instance_name"`
		Features      []string `json:"features"`
		Compatibility struct {
			APIVersion    int    `json:"api_version"`
			MinCLIVersion string `json:"min_cli_version"`
		} `json:"compatibility"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &meta); err != nil {
		t.Fatal(err)
	}
	if meta.InstanceName != "Study Notes" {
		t.Errorf("meta instance_name = %q, want Study Notes", meta.InstanceName)
	}
	if meta.Compatibility.APIVersion != 1 || meta.Compatibility.MinCLIVersion == "" {
		t.Errorf("meta compatibility = %+v", meta.Compatibility)
	}
	projectFeature := false
	for _, feature := range meta.Features {
		if feature == "projects" {
			projectFeature = true
		}
	}
	if !projectFeature {
		t.Errorf("meta features = %v, want projects", meta.Features)
	}

	rec = client.do(http.MethodPatch, "/api/v1/settings", `{"public_url":"not-a-url","instance_name":"Should Not Stick"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("patch with invalid URL = %d, want 400", rec.Code)
	}

	invalid := []string{
		`{}`,
		`{"instance_name":""}`,
		`{"instance_name":"   "}`,
		fmt.Sprintf(`{"instance_name":%q}`, strings.Repeat("x", 65)),
		`not json`,
	}
	for _, body := range invalid {
		rec = client.do(http.MethodPatch, "/api/v1/settings", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("patch settings %q = %d, want 400", body, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
			t.Errorf("patch settings %q content type = %q, want problem+json", body, ct)
		}
	}

	rec = client.do(http.MethodGet, "/api/v1/settings", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get settings after invalid patches = %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &settings); err != nil {
		t.Fatal(err)
	}
	if settings.InstanceName != "Study Notes" || settings.PublicURL != "https://notes.example.com" {
		t.Errorf("settings after invalid patches = %+v", settings)
	}
}
