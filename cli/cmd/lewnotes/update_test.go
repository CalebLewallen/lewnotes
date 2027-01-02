package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type updateEnvelope struct {
	OK       bool         `json:"ok"`
	Data     updateResult `json:"data"`
	Warnings []string     `json:"warnings"`
	Error    *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func decodeUpdateEnvelope(t *testing.T, stdout string) updateEnvelope {
	t.Helper()
	var env updateEnvelope
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("update output is not JSON: %v\n%s", err, stdout)
	}
	return env
}

func releaseArchiveName() string {
	name := fmt.Sprintf("lewnotes_%s_%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		return name + ".zip"
	}
	return name + ".tar.gz"
}

func makeTarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	hdr := &tar.Header{Name: name, Mode: 0o755, Size: int64(len(content))}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeZip(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func newReleaseServer(t *testing.T, latest string, binary []byte, corruptChecksum bool) *httptest.Server {
	t.Helper()
	archiveName := releaseArchiveName()
	var archive []byte
	if runtime.GOOS == "windows" {
		archive = makeZip(t, "lewnotes.exe", binary)
	} else {
		archive = makeTarGz(t, "lewnotes", binary)
	}
	sum := sha256.Sum256(archive)
	checksum := hex.EncodeToString(sum[:])
	if corruptChecksum {
		checksum = strings.Repeat("0", 64)
	}
	tag := "v" + latest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			http.Redirect(w, r, "/tag/"+tag, http.StatusFound)
		case "/tag/" + tag:
			w.WriteHeader(http.StatusOK)
		case "/download/" + tag + "/" + archiveName:
			_, _ = w.Write(archive)
		case "/download/" + tag + "/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", checksum, archiveName)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func setupUpdateTest(t *testing.T, serverVersion, latest, currentVersion string, configure func(*fakeServer), binary []byte, corruptChecksum bool) (cfgPath, target string) {
	t.Helper()
	f := newFakeServer(t)
	f.serverVersion = serverVersion
	if configure != nil {
		configure(f)
	}
	cfgPath = writeConfig(t, f)
	release := newReleaseServer(t, latest, binary, corruptChecksum)
	t.Setenv("LEWNOTES_UPDATE_BASE", release.URL)

	target = filepath.Join(t.TempDir(), "lewnotes")
	if err := os.WriteFile(target, []byte("old binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	previousExecutable := executablePath
	executablePath = func() (string, error) { return target, nil }
	t.Cleanup(func() { executablePath = previousExecutable })

	previousVersion := version
	version = currentVersion
	t.Cleanup(func() { version = previousVersion })
	return cfgPath, target
}

func TestUpdateInstallsLatestBinary(t *testing.T) {
	cfgPath, target := setupUpdateTest(t, "0.2.1", "0.2.1", "0.2.0", nil, []byte("new binary"), false)

	stdout, stderr, code := runCLI(t, "update", "--yes", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("update exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	env := decodeUpdateEnvelope(t, stdout)
	if !env.OK || !env.Data.UpdateAvailable || !env.Data.Updated {
		t.Fatalf("update data = %+v", env.Data)
	}
	if env.Data.CurrentVersion != "0.2.0" || env.Data.LatestVersion != "0.2.1" || env.Data.ServerVersion != "0.2.1" {
		t.Errorf("update versions = %+v", env.Data)
	}
	if env.Data.Path != target {
		t.Errorf("update path = %q, want %q", env.Data.Path, target)
	}
	if len(env.Warnings) != 0 {
		t.Errorf("unexpected warnings: %v", env.Warnings)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new binary" {
		t.Errorf("binary content = %q, want new binary", data)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Errorf("updated binary mode = %o, want executable", info.Mode().Perm())
	}

	version = "0.2.1"
	stdout, stderr, code = runCLI(t, "update", "--check", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("second update check exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	env = decodeUpdateEnvelope(t, stdout)
	if env.Data.UpdateAvailable || env.Data.Updated {
		t.Errorf("already-latest check = %+v", env.Data)
	}
}

func TestUpdateWarnsAndRequiresConfirmationWhenAheadOfServer(t *testing.T) {
	cfgPath, target := setupUpdateTest(t, "0.2.0", "0.3.0", "0.2.0", nil, []byte("new binary"), false)

	stdout, stderr, code := runCLI(t, "update", "--json", "--config", cfgPath)
	if code != 2 {
		t.Fatalf("update without --yes exit = %d, want 2, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	env := decodeUpdateEnvelope(t, stdout)
	if env.OK || env.Error == nil || env.Error.Code != "usage" {
		t.Fatalf("update without --yes envelope = %+v", env)
	}
	if !warningsContain(env.Warnings, "The update will introduce features incompatible with the server") || !warningsContain(env.Warnings, updateDocsURL) {
		t.Errorf("warnings = %v, want ahead-of-server warning with docs link", env.Warnings)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old binary" {
		t.Errorf("binary changed without confirmation: %q", data)
	}

	stdout, stderr, code = runCLI(t, "update", "--yes", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("update --yes exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	env = decodeUpdateEnvelope(t, stdout)
	if !env.Data.Updated || len(env.Warnings) == 0 {
		t.Errorf("update --yes data=%+v warnings=%v", env.Data, env.Warnings)
	}
	data, err = os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "new binary" {
		t.Errorf("binary content after --yes = %q", data)
	}
}

func TestUpdateWarnsWhenServerHasBreakingChanges(t *testing.T) {
	cfgPath, _ := setupUpdateTest(t, "0.3.0", "0.3.0", "0.2.0", func(f *fakeServer) {
		f.minCLIVersion = "0.3.0"
		f.breakingChanges = []string{"0.3.0: removed legacy note search endpoint"}
	}, []byte("new binary"), false)

	stdout, stderr, code := runCLI(t, "update", "--check", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("update --check exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	env := decodeUpdateEnvelope(t, stdout)
	if !warningsContain(env.Warnings, "The server has been upgraded with breaking changes") ||
		!warningsContain(env.Warnings, "removed legacy note search endpoint") ||
		!warningsContain(env.Warnings, "lewnotes update") {
		t.Errorf("warnings = %v, want breaking-change warning and update hint", env.Warnings)
	}
	if warningsContain(env.Warnings, "The update will introduce features incompatible") {
		t.Errorf("same-version check should not warn about being ahead: %v", env.Warnings)
	}
}

func TestUpdateWarnsMissingCLIFeatures(t *testing.T) {
	cfgPath, _ := setupUpdateTest(t, "0.3.0", "0.3.0", "0.2.0", func(f *fakeServer) {
		f.metaFeatures = append(f.metaFeatures, "future-feature")
	}, []byte("new binary"), false)

	stdout, stderr, code := runCLI(t, "update", "--check", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("update --check exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	env := decodeUpdateEnvelope(t, stdout)
	if !warningsContain(env.Warnings, "The CLI isn't compatible with all features running on the server") ||
		!warningsContain(env.Warnings, "future-feature") {
		t.Errorf("warnings = %v, want missing-feature warning", env.Warnings)
	}
}

func TestUpdateWarnsWhenServerLacksCLICommands(t *testing.T) {
	cfgPath, target := setupUpdateTest(t, "0.2.2", "0.2.2", "0.2.1", func(f *fakeServer) {
		f.metaFeatures = []string{"notes", "wikilinks", "search", "tree", "directories", "attachments", "whiteboards", "todos", "trash", "sse"}
	}, []byte("new binary"), false)

	stdout, stderr, code := runCLI(t, "update", "--json", "--config", cfgPath)
	if code != 2 {
		t.Fatalf("update without --yes exit = %d, want 2, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	env := decodeUpdateEnvelope(t, stdout)
	if !warningsContain(env.Warnings, "The update will introduce features incompatible with the server") ||
		!warningsContain(env.Warnings, "projects") {
		t.Errorf("warnings = %v, want missing command warning naming projects", env.Warnings)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateCheckWithoutServer(t *testing.T) {
	release := newReleaseServer(t, "0.2.1", []byte("new binary"), false)
	t.Setenv("LEWNOTES_UPDATE_BASE", release.URL)
	t.Setenv("LEWNOTES_SERVER", "")
	t.Setenv("LEWNOTES_TOKEN", "")
	previousVersion := version
	version = "0.2.0"
	t.Cleanup(func() { version = previousVersion })

	stdout, stderr, code := runCLI(t, "update", "--check", "--json", "--config", filepath.Join(t.TempDir(), "missing.toml"))
	if code != 0 {
		t.Fatalf("update --check without server exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	env := decodeUpdateEnvelope(t, stdout)
	if !env.OK || !env.Data.UpdateAvailable || env.Data.ServerVersion != "" {
		t.Errorf("unauthenticated check = %+v", env)
	}
	if len(env.Warnings) != 0 {
		t.Errorf("unauthenticated check warnings = %v, want none", env.Warnings)
	}
}

func TestUpdateChecksumMismatchLeavesBinary(t *testing.T) {
	cfgPath, target := setupUpdateTest(t, "0.2.0", "0.2.1", "0.2.0", nil, []byte("new binary"), true)

	stdout, stderr, code := runCLI(t, "update", "--yes", "--json", "--config", cfgPath)
	if code != 1 {
		t.Fatalf("update with bad checksum exit = %d, want 1, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	env := decodeUpdateEnvelope(t, stdout)
	if env.OK || env.Error == nil || !strings.Contains(env.Error.Message, "checksum mismatch") {
		t.Fatalf("checksum failure envelope = %+v", env)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old binary" {
		t.Errorf("binary changed after checksum failure: %q", data)
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
		ok   bool
	}{
		{"0.2.1", "0.2.0", 1, true},
		{"v0.2.1", "0.2.1", 0, true},
		{"0.2.10", "0.2.9", 1, true},
		{"1.0.0-rc1", "1.0.0", 0, true},
		{"dev", "0.2.0", 0, false},
		{"test", "0.2.0", 0, false},
	}
	for _, tc := range cases {
		got, ok := compareVersions(tc.a, tc.b)
		if ok != tc.ok || got != tc.want {
			t.Errorf("compareVersions(%q, %q) = (%d, %v), want (%d, %v)", tc.a, tc.b, got, ok, tc.want, tc.ok)
		}
	}
}

func warningsContain(warnings []string, needle string) bool {
	for _, warning := range warnings {
		if strings.Contains(warning, needle) {
			return true
		}
	}
	return false
}
