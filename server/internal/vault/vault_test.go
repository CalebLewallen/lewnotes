package vault

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func newVault(t *testing.T) *Vault {
	t.Helper()
	v, err := Open(t.TempDir(), []string{"node_modules/**"})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	return v
}

func TestResolveRejectsUnsafePaths(t *testing.T) {
	v := newVault(t)

	for _, rel := range []string{
		"",
		".",
		"..",
		"../secret.md",
		"a/../../secret.md",
		"/etc/passwd",
		".lewnotes/index.db",
	} {
		if _, err := v.Resolve(rel); err == nil {
			t.Errorf("Resolve(%q) error = nil, want rejection", rel)
		}
	}
}

func TestResolveAllowsNestedNewPath(t *testing.T) {
	v := newVault(t)

	full, err := v.Resolve("notes/2026/plan.md")
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if !strings.HasPrefix(full, v.Root()) {
		t.Errorf("resolved %q outside root %q", full, v.Root())
	}
}

func TestResolveRejectsSymlinkEscape(t *testing.T) {
	v := newVault(t)

	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(v.Root(), "escape")); err != nil {
		t.Fatal(err)
	}

	_, err := v.Resolve("escape/secret.md")
	if err == nil {
		t.Fatal("Resolve() error = nil, want symlink escape rejection")
	}
	if !errors.Is(err, ErrEscapesVault) {
		t.Errorf("error = %v, want ErrEscapesVault", err)
	}
}

func TestWriteAtomicRoundTrip(t *testing.T) {
	v := newVault(t)

	if err := v.WriteAtomic("notes/a.md", []byte("hello"), 0o644); err != nil {
		t.Fatalf("WriteAtomic() error = %v", err)
	}
	data, info, err := v.Read("notes/a.md")
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if string(data) != "hello" {
		t.Errorf("content = %q, want hello", data)
	}
	if info.Size() != 5 {
		t.Errorf("size = %d, want 5", info.Size())
	}

	entries, err := os.ReadDir(filepath.Join(v.Root(), "notes"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("directory has %d entries, want only a.md (no temp files)", len(entries))
	}
}

func TestTrashLifecycle(t *testing.T) {
	v := newVault(t)
	if err := v.WriteAtomic("inbox/Kitchen.md", []byte("# Kitchen\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	trashPath, err := v.MoveToTrash("inbox/Kitchen.md")
	if err != nil {
		t.Fatalf("MoveToTrash() error = %v", err)
	}
	if !strings.HasPrefix(trashPath, ".lewnotes/trash/") {
		t.Fatalf("trashPath = %q", trashPath)
	}
	entries, err := v.ListTrash()
	if err != nil {
		t.Fatalf("ListTrash() error = %v", err)
	}
	if len(entries) != 1 || entries[0].OriginalPath != "inbox/Kitchen.md" || entries[0].ETag == "" {
		t.Fatalf("entries = %+v", entries)
	}
	if _, err := v.Stat("inbox/Kitchen.md"); err == nil {
		t.Fatal("trashed file still resolvable in the vault")
	}

	if _, err := v.RestoreTrash(entries[0].Name, "inbox/Kitchen.md"); err != nil {
		t.Fatalf("RestoreTrash() error = %v", err)
	}
	if data, _, err := v.Read("inbox/Kitchen.md"); err != nil || string(data) != "# Kitchen\n" {
		t.Fatalf("restored data = %q, %v", data, err)
	}
	if entries, err := v.ListTrash(); err != nil || len(entries) != 0 {
		t.Fatalf("trash after restore = %+v, %v", entries, err)
	}

	// Restore refuses to overwrite an existing destination.
	trashPath, err = v.MoveToTrash("inbox/Kitchen.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := v.WriteAtomic("inbox/Kitchen.md", []byte("replacement"), 0o644); err != nil {
		t.Fatal(err)
	}
	name := filepath.Base(filepath.FromSlash(trashPath))
	if _, err := v.RestoreTrash(name, "inbox/Kitchen.md"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("RestoreTrash(existing) error = %v, want ErrExist", err)
	}
	if err := v.PurgeTrash(name); err != nil {
		t.Fatalf("PurgeTrash() error = %v", err)
	}
	if entries, err := v.ListTrash(); err != nil || len(entries) != 0 {
		t.Fatalf("trash after purge = %+v, %v", entries, err)
	}
}

func TestTrashMovesFolders(t *testing.T) {
	v := newVault(t)
	if err := v.WriteAtomic("projects/A.md", []byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	trashPath, err := v.MoveToTrash("projects")
	if err != nil {
		t.Fatalf("MoveToTrash(folder) error = %v", err)
	}
	if _, err := v.Stat("projects"); err == nil {
		t.Fatal("trashed folder still exists")
	}
	entries, err := v.ListTrash()
	if err != nil || len(entries) != 1 || !entries[0].IsDir || entries[0].OriginalPath != "projects" {
		t.Fatalf("trash entries = %+v, %v", entries, err)
	}
	name := filepath.Base(filepath.FromSlash(trashPath))
	if _, err := v.RestoreTrash(name, "archive/projects"); err != nil {
		t.Fatalf("RestoreTrash(folder) error = %v", err)
	}
	if data, _, err := v.Read("archive/projects/A.md"); err != nil || string(data) != "# A\n" {
		t.Fatalf("restored folder file = %q, %v", data, err)
	}
}

func TestWalkSkipsIgnored(t *testing.T) {
	v := newVault(t)

	files := map[string]string{
		"notes/a.md":            "a",
		"todos/t.md":            "t",
		"README.txt":            "readme",
		".obsidian/app.json":    "{}",
		"node_modules/pkg/x.md": "x",
	}
	for rel, body := range files {
		full := filepath.Join(v.Root(), filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var got []string
	if err := v.Walk(func(rel string, _ os.FileInfo) error {
		got = append(got, rel)
		return nil
	}); err != nil {
		t.Fatalf("Walk() error = %v", err)
	}
	sort.Strings(got)

	want := []string{"README.txt", "notes/a.md", "todos/t.md"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("Walk() = %v, want %v", got, want)
	}
}
