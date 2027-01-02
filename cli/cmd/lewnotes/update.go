package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/caleblewallen/lewnotes/cli/client"
)

const (
	defaultUpdateBase = "https://github.com/caleblewallen/lewnotes/releases"
	updateDocsURL     = "https://github.com/CalebLewallen/lewnotes#server-and-web-ui-docker-compose"
)

// cliFeatures lists the server features this CLI knows how to use. Keep it in
// sync with the feature list returned by GET /api/v1/meta.
var cliFeatures = []string{
	"notes", "wikilinks", "search", "tree", "directories", "attachments",
	"whiteboards", "todos", "trash", "sse", "projects",
}

// executablePath is replaced in tests so updates never overwrite the test
// binary.
var executablePath = os.Executable

var updateHTTPClient = &http.Client{Timeout: 2 * time.Minute}

type semver struct {
	major int
	minor int
	patch int
}

func parseSemver(raw string) (semver, bool) {
	value := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "v"))
	if i := strings.IndexAny(value, "-+"); i >= 0 {
		value = value[:i]
	}
	parts := strings.Split(value, ".")
	if len(parts) != 3 {
		return semver{}, false
	}
	var numbers [3]int
	for i, part := range parts {
		if part == "" {
			return semver{}, false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return semver{}, false
			}
			numbers[i] = numbers[i]*10 + int(r-'0')
		}
	}
	return semver{major: numbers[0], minor: numbers[1], patch: numbers[2]}, true
}

func compareSemver(a, b semver) int {
	switch {
	case a.major != b.major:
		if a.major < b.major {
			return -1
		}
		return 1
	case a.minor != b.minor:
		if a.minor < b.minor {
			return -1
		}
		return 1
	case a.patch != b.patch:
		if a.patch < b.patch {
			return -1
		}
		return 1
	default:
		return 0
	}
}

// compareVersions returns -1, 0, or 1 when both versions parse; ok is false
// for dev or otherwise non-semver builds.
func compareVersions(a, b string) (int, bool) {
	av, aok := parseSemver(a)
	bv, bok := parseSemver(b)
	if !aok || !bok {
		return 0, false
	}
	return compareSemver(av, bv), true
}

type serverCompatibility struct {
	Version       string
	Features      []string
	Compatibility client.Compatibility
}

// checkServerCompatibility asks the configured server for its version,
// features, and compatibility metadata. Unless authenticated it returns
// ok=false without failing the update.
func checkServerCompatibility(a *app) (serverCompatibility, bool, error) {
	if err := a.connect(false); err != nil {
		var usage *usageError
		if errors.As(err, &usage) {
			return serverCompatibility{}, false, nil
		}
		return serverCompatibility{}, false, err
	}
	if strings.TrimSpace(a.c.Token) == "" {
		return serverCompatibility{}, false, nil
	}
	ctx, cancel := contextWithTimeout(a.opts)
	defer cancel()
	health, err := a.c.Health(ctx)
	if err != nil {
		return serverCompatibility{}, false, fmt.Errorf("check server version: %w", err)
	}
	meta, err := a.c.Meta(ctx)
	if err != nil {
		var apiErr *client.APIError
		if errors.As(err, &apiErr) && apiErr.IsAuth() {
			return serverCompatibility{}, false, nil
		}
		return serverCompatibility{}, false, fmt.Errorf("check server compatibility: %w", err)
	}
	serverVersion := meta.Version
	if serverVersion == "" {
		serverVersion = health.Version
	}
	compat := meta.Compatibility
	if compat.APIVersion == 0 && compat.MinCLIVersion == "" && len(compat.BreakingChanges) == 0 {
		compat = health.Compatibility
	}
	return serverCompatibility{
		Version:       serverVersion,
		Features:      meta.Features,
		Compatibility: compat,
	}, true, nil
}

// missingFeatures returns the sorted features in want that are absent from
// have. An empty have list means feature discovery is unavailable, so nothing
// is reported as missing.
func missingFeatures(want, have []string) []string {
	if len(have) == 0 {
		return nil
	}
	haveSet := make(map[string]bool, len(have))
	for _, feature := range have {
		haveSet[feature] = true
	}
	seen := map[string]bool{}
	var missing []string
	for _, feature := range want {
		if feature == "" || haveSet[feature] || seen[feature] {
			continue
		}
		seen[feature] = true
		missing = append(missing, feature)
	}
	sort.Strings(missing)
	return missing
}

func currentCompatibilityWarnings(current string, server serverCompatibility) []string {
	var warnings []string
	if missing := missingFeatures(server.Features, cliFeatures); len(missing) > 0 {
		warnings = append(warnings,
			"The CLI isn't compatible with all features running on the server (missing: "+strings.Join(missing, ", ")+"). Consider upgrading to the latest version with `lewnotes update`.")
	}
	if cmp, ok := compareVersions(current, server.Compatibility.MinCLIVersion); ok && cmp < 0 {
		message := "The server has been upgraded with breaking changes, upgrade the CLI as soon as possible to ensure compatibility. Run `lewnotes update` as soon as possible."
		if len(server.Compatibility.BreakingChanges) > 0 {
			message += " Server reports: " + strings.Join(server.Compatibility.BreakingChanges, "; ") + "."
		}
		warnings = append(warnings, message)
	}
	return warnings
}

func updateCompatibilityWarnings(candidate string, server serverCompatibility) []string {
	ahead := false
	if cmp, ok := compareVersions(candidate, server.Version); ok && cmp > 0 {
		ahead = true
	}
	missingOnServer := missingFeatures(cliFeatures, server.Features)
	if !ahead && len(missingOnServer) == 0 {
		return nil
	}
	message := "The update will introduce features incompatible with the server and may result in a frustrating experience. Please upgrade to the latest server version as soon as possible. Upgrade instructions can be found at " + updateDocsURL + "."
	if len(missingOnServer) > 0 {
		message += " The server does not provide these CLI features: " + strings.Join(missingOnServer, ", ") + "."
	}
	return []string{message}
}

type updateResult struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version"`
	UpdateAvailable bool   `json:"update_available"`
	Updated         bool   `json:"updated"`
	Path            string `json:"path,omitempty"`
	ServerVersion   string `json:"server_version,omitempty"`
	Cancelled       bool   `json:"cancelled,omitempty"`
}

func runUpdate(a *app, args []string) int {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	checkOnly := fs.Bool("check", false, "report the latest release and server compatibility without installing")
	yes := fs.Bool("yes", false, "update without prompting even when the server may be incompatible")
	rest, err := parseCommandFlags(fs, args)
	if err != nil {
		return a.out.fail(err)
	}
	if len(rest) != 0 {
		return a.out.fail(&usageError{message: "update takes no positional arguments"})
	}

	current := version
	base := strings.TrimRight(firstNonEmpty(os.Getenv("LEWNOTES_UPDATE_BASE"), defaultUpdateBase), "/")
	checkCtx, checkCancel := context.WithTimeout(context.Background(), 30*time.Second)
	latest, err := latestRelease(checkCtx, base)
	checkCancel()
	if err != nil {
		return a.out.fail(fmt.Errorf("check latest release: %w", err))
	}

	result := updateResult{CurrentVersion: current, LatestVersion: latest.Version}
	if cmp, ok := compareVersions(current, latest.Version); !ok || cmp < 0 {
		result.UpdateAvailable = true
	}

	var warnings []string
	server, hasServer, compatErr := checkServerCompatibility(a)
	if compatErr != nil {
		warnings = append(warnings, "Could not check server compatibility: "+compatErr.Error())
	}
	var updateWarnings []string
	if hasServer {
		result.ServerVersion = server.Version
		warnings = append(warnings, currentCompatibilityWarnings(current, server)...)
		updateWarnings = updateCompatibilityWarnings(latest.Version, server)
		warnings = append(warnings, updateWarnings...)
	}
	a.out.warnings = warnings
	if !a.out.json && !a.out.quiet {
		for _, warning := range warnings {
			fmt.Fprintf(a.out.err, "warning: %s\n", warning)
		}
	}

	if !result.UpdateAvailable {
		return a.out.ok(result, func() {
			fmt.Fprintf(a.out.out, "lewnotes %s is already the latest version.\n", current)
		})
	}
	if *checkOnly {
		return a.out.ok(result, func() {
			fmt.Fprintf(a.out.out, "Update available: %s -> %s\n", current, latest.Version)
		})
	}
	if len(updateWarnings) > 0 && !*yes {
		if a.out.json || !stdinIsTerminal() {
			return a.out.fail(&usageError{message: "the update may be incompatible with the server; rerun with --yes to continue"})
		}
		fmt.Fprint(a.out.err, "Proceed with the update anyway? [y/N] ")
		line, readErr := bufio.NewReader(os.Stdin).ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return a.out.fail(fmt.Errorf("read confirmation: %w", readErr))
		}
		answer := strings.ToLower(strings.TrimSpace(line))
		if answer != "y" && answer != "yes" {
			result.Cancelled = true
			return a.out.ok(result, func() { fmt.Fprintln(a.out.out, "Update cancelled.") })
		}
	}

	installedPath, err := downloadAndInstall(base, latest)
	if err != nil {
		return a.out.fail(err)
	}
	result.Updated = true
	result.Path = installedPath
	return a.out.ok(result, func() {
		fmt.Fprintf(a.out.out, "Updated lewnotes %s -> %s (%s)\n", current, latest.Version, installedPath)
	})
}

type release struct {
	Version string
	Tag     string
}

func latestRelease(ctx context.Context, base string) (release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/latest", nil)
	if err != nil {
		return release{}, err
	}
	req.Header.Set("User-Agent", "lewnotes/"+version)
	httpClient := *updateHTTPClient
	httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return release{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return release{}, fmt.Errorf("latest release returned HTTP %d", resp.StatusCode)
	}
	location := resp.Header.Get("Location")
	parsed, err := url.Parse(location)
	if err != nil || !strings.Contains(parsed.Path, "/tag/") {
		return release{}, fmt.Errorf("latest release redirect had no tag: %q", location)
	}
	tag := path.Base(strings.TrimRight(parsed.Path, "/"))
	if tag == "" || tag == "." || tag == "/" {
		return release{}, fmt.Errorf("latest release redirect had no tag: %q", location)
	}
	return release{Version: strings.TrimPrefix(tag, "v"), Tag: tag}, nil
}

func downloadAndInstall(base string, rel release) (string, error) {
	archiveName := fmt.Sprintf("lewnotes_%s_%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		archiveName += ".zip"
	} else {
		archiveName += ".tar.gz"
	}
	downloadBase := base + "/download/" + url.PathEscape(rel.Tag) + "/"
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	archiveData, err := fetchBytes(ctx, downloadBase+archiveName)
	if err != nil {
		return "", fmt.Errorf("download %s: %w", archiveName, err)
	}
	checksumsData, err := fetchBytes(ctx, downloadBase+"checksums.txt")
	if err != nil {
		return "", fmt.Errorf("download checksums.txt: %w", err)
	}
	expected := checksumFor(string(checksumsData), archiveName)
	if expected == "" {
		return "", fmt.Errorf("checksums.txt has no entry for %s", archiveName)
	}
	sum := sha256.Sum256(archiveData)
	actual := hex.EncodeToString(sum[:])
	if !strings.EqualFold(actual, expected) {
		return "", fmt.Errorf("checksum mismatch for %s: expected %s, got %s", archiveName, expected, actual)
	}
	binary, err := extractBinary(archiveData, runtime.GOOS)
	if err != nil {
		return "", err
	}
	target, err := executablePath()
	if err != nil {
		return "", fmt.Errorf("locate current executable: %w", err)
	}
	if err := replaceExecutable(target, binary); err != nil {
		return "", err
	}
	return target, nil
}

func fetchBytes(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "lewnotes/"+version)
	resp, err := updateHTTPClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 200<<20))
}

func checksumFor(checksums, name string) string {
	for _, line := range strings.Split(checksums, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		file := strings.TrimPrefix(fields[1], "*")
		if file == name || path.Base(file) == name {
			return fields[0]
		}
	}
	return ""
}

func extractBinary(archive []byte, goos string) ([]byte, error) {
	if goos == "windows" {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, fmt.Errorf("read release archive: %w", err)
		}
		for _, file := range zr.File {
			if file.FileInfo().IsDir() || path.Base(file.Name) != "lewnotes.exe" {
				continue
			}
			rc, err := file.Open()
			if err != nil {
				return nil, fmt.Errorf("read release archive: %w", err)
			}
			data, err := io.ReadAll(io.LimitReader(rc, 200<<20))
			rc.Close()
			if err != nil {
				return nil, fmt.Errorf("read release archive: %w", err)
			}
			return data, nil
		}
		return nil, errors.New("release archive did not contain lewnotes.exe")
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, fmt.Errorf("read release archive: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read release archive: %w", err)
		}
		if header.Typeflag != tar.TypeReg || path.Base(header.Name) != "lewnotes" {
			continue
		}
		data, err := io.ReadAll(io.LimitReader(tr, 200<<20))
		if err != nil {
			return nil, fmt.Errorf("read release archive: %w", err)
		}
		return data, nil
	}
	return nil, errors.New("release archive did not contain lewnotes")
}

func replaceExecutable(target string, binary []byte) error {
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		target = resolved
	}
	dir := filepath.Dir(target)
	temp, err := os.CreateTemp(dir, ".lewnotes-update-*")
	if err != nil {
		return fmt.Errorf("create temporary binary next to %s: %w (check permissions for %s)", target, err, dir)
	}
	tempPath := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()
	if _, err := temp.Write(binary); err != nil {
		temp.Close()
		return fmt.Errorf("write temporary binary: %w", err)
	}
	if err := temp.Chmod(0o755); err != nil {
		temp.Close()
		return fmt.Errorf("make temporary binary executable: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary binary: %w", err)
	}
	if err := os.Rename(tempPath, target); err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}
	cleanup = false
	return nil
}
