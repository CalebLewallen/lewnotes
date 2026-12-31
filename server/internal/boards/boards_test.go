package boards_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caleblewallen/lewnotes/server/internal/boards"
	"github.com/caleblewallen/lewnotes/server/internal/events"
	"github.com/caleblewallen/lewnotes/server/internal/index"
	"github.com/caleblewallen/lewnotes/server/internal/vault"
)

const twoElementScene = `{"type":"excalidraw","version":2,"source":"test","elements":[{"id":"a","type":"rectangle"},{"id":"b","type":"ellipse"}],"appState":{},"files":{"file1":{"id":"file1"}}}`

func newBoardService(t *testing.T, maxBytes int64) (*boards.Service, *vault.Vault, *index.Index, *events.Hub) {
	t.Helper()
	v, err := vault.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatalf("vault.Open() error = %v", err)
	}
	ix, err := index.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("index.Open() error = %v", err)
	}
	t.Cleanup(func() { _ = ix.Close() })
	hub := events.New(events.Options{Buffer: 20})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := boards.New(boards.Options{Vault: v, Index: ix, Events: hub, Logger: logger, MaxBytes: maxBytes})
	return svc, v, ix, hub
}

func TestCleanPath(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"whiteboards/Diagram", "whiteboards/Diagram.excalidraw", false},
		{"whiteboards/diagram.excalidraw", "whiteboards/diagram.excalidraw", false},
		{"/whiteboards/UPPER.EXCALIDRAW", "whiteboards/UPPER.EXCALIDRAW", false},
		{"  whiteboards//a  ", "whiteboards/a.excalidraw", false},
		{"", "", true},
		{"../escape", "", true},
		{".hidden/x", "", true},
		{"whiteboards/.hidden", "", true},
		{"notes/a.md", "", true},
		{"whiteboards/a.txt", "", true},
		{"whiteboards/..", "", true},
	}
	for _, tt := range tests {
		got, err := boards.CleanPath(tt.in)
		if tt.wantErr {
			if !errors.Is(err, boards.ErrInvalidPath) {
				t.Errorf("CleanPath(%q) error = %v, want ErrInvalidPath", tt.in, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("CleanPath(%q) error = %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("CleanPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		want    boards.Meta
		wantErr bool
	}{
		{"empty", `{"type":"excalidraw","version":2,"source":"x","elements":[],"appState":{},"files":{}}`, boards.Meta{}, false},
		{"two elements and files", twoElementScene, boards.Meta{ElementCount: 2, HasFiles: true}, false},
		{"no files key", `{"type":"excalidraw","elements":[{}]}`, boards.Meta{ElementCount: 1}, false},
		{"not json", `{`, boards.Meta{}, true},
		{"null", `null`, boards.Meta{}, true},
		{"wrong type", `{"type":"drawio","elements":[]}`, boards.Meta{}, true},
		{"missing type", `{"elements":[]}`, boards.Meta{}, true},
		{"missing elements", `{"type":"excalidraw"}`, boards.Meta{}, true},
		{"elements object", `{"type":"excalidraw","elements":{}}`, boards.Meta{}, true},
		{"elements null", `{"type":"excalidraw","elements":null}`, boards.Meta{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := boards.Validate([]byte(tt.body))
			if tt.wantErr {
				if !errors.Is(err, boards.ErrInvalidBoard) {
					t.Fatalf("Validate() error = %v, want ErrInvalidBoard", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Validate() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("Validate() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestCreateReadUpdateAndETag(t *testing.T) {
	ctx := context.Background()
	svc, _, _, _ := newBoardService(t, 0)

	created, err := svc.Create(ctx, "whiteboards/Kitchen")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.Path != "whiteboards/Kitchen.excalidraw" || created.ETag == "" || created.ElementCount != 0 || created.HasFiles {
		t.Fatalf("Create() = %+v", created)
	}
	if _, err := svc.Create(ctx, "whiteboards/Kitchen.excalidraw"); !errors.Is(err, boards.ErrExists) {
		t.Fatalf("duplicate Create() error = %v, want ErrExists", err)
	}

	data, etag, err := svc.Read(ctx, "whiteboards/Kitchen")
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if etag != created.ETag {
		t.Fatalf("Read() etag = %q, want %q", etag, created.ETag)
	}
	var scene map[string]any
	if err := json.Unmarshal(data, &scene); err != nil {
		t.Fatalf("created scene is not JSON: %v", err)
	}
	if scene["type"] != "excalidraw" {
		t.Fatalf("created scene type = %v", scene["type"])
	}

	if _, err := svc.Update(ctx, "whiteboards/Kitchen", []byte(twoElementScene), ""); !errors.Is(err, boards.ErrPreconditionRequired) {
		t.Fatalf("Update without If-Match error = %v, want ErrPreconditionRequired", err)
	}
	if _, err := svc.Update(ctx, "whiteboards/Kitchen", []byte(`{"type":"excalidraw","elements":{}}`), etag); !errors.Is(err, boards.ErrInvalidBoard) {
		t.Fatalf("invalid Update error = %v, want ErrInvalidBoard", err)
	}
	stale := `"` + strings.Repeat("0", 64) + `"`
	var conflict *boards.ConflictError
	if _, err := svc.Update(ctx, "whiteboards/Kitchen", []byte(twoElementScene), stale); !errors.As(err, &conflict) {
		t.Fatalf("stale Update error = %v, want ConflictError", err)
	}
	if conflict.ETag != etag {
		t.Fatalf("conflict ETag = %q, want %q", conflict.ETag, etag)
	}

	updated, err := svc.Update(ctx, "whiteboards/Kitchen", []byte(twoElementScene), etag)
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.ETag == etag || updated.ElementCount != 2 || !updated.HasFiles {
		t.Fatalf("Update() = %+v", updated)
	}
	list, err := svc.List(ctx)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if list.Total != 1 || len(list.Whiteboards) != 1 || list.Whiteboards[0] != (boards.Summary{
		Path: updated.Path, ETag: updated.ETag, Size: updated.Size,
		ElementCount: 2, HasFiles: true, UpdatedAt: updated.UpdatedAt,
	}) {
		t.Fatalf("List() = %+v", list)
	}
	if _, _, err := svc.Read(ctx, "whiteboards/Missing"); !errors.Is(err, boards.ErrNotFound) {
		t.Fatalf("missing Read() error = %v, want ErrNotFound", err)
	}
}

func TestMoveRenamesFileAndIndex(t *testing.T) {
	ctx := context.Background()
	svc, v, _, _ := newBoardService(t, 0)
	if _, err := svc.Create(ctx, "whiteboards/Kitchen"); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	_, etag, err := svc.Read(ctx, "whiteboards/Kitchen")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, "whiteboards/Kitchen", []byte(twoElementScene), etag); err != nil {
		t.Fatal(err)
	}

	result, err := svc.Move(ctx, "whiteboards/Kitchen", "inbox/Plan", true)
	if err != nil {
		t.Fatalf("Move() error = %v", err)
	}
	if !result.Moved || result.Whiteboard.Path != "inbox/Plan.excalidraw" || result.Whiteboard.ElementCount != 2 || !result.Whiteboard.HasFiles {
		t.Fatalf("Move() = %+v", result)
	}
	if _, err := os.Stat(filepath.Join(v.Root(), filepath.FromSlash("whiteboards/Kitchen.excalidraw"))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old file still exists: %v", err)
	}
	data, movedETag, err := svc.Read(ctx, "inbox/Plan")
	if err != nil || string(data) != twoElementScene || movedETag != result.Whiteboard.ETag {
		t.Fatalf("Read(moved) = %q, %q, %v", data, movedETag, err)
	}
	if _, _, err := svc.Read(ctx, "whiteboards/Kitchen"); !errors.Is(err, boards.ErrNotFound) {
		t.Fatalf("Read(old) error = %v, want ErrNotFound", err)
	}
	list, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 1 || list.Whiteboards[0].Path != "inbox/Plan.excalidraw" {
		t.Fatalf("List() = %+v", list)
	}

	if _, err := svc.Create(ctx, "inbox/Taken"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Move(ctx, "inbox/Plan", "inbox/Taken", true); !errors.Is(err, boards.ErrExists) {
		t.Fatalf("Move(existing) error = %v, want ErrExists", err)
	}
	if _, err := svc.Move(ctx, "inbox/Missing", "inbox/Other", true); !errors.Is(err, boards.ErrNotFound) {
		t.Fatalf("Move(missing) error = %v, want ErrNotFound", err)
	}
	same, err := svc.Move(ctx, "inbox/Plan", "inbox/Plan.excalidraw", true)
	if err != nil || same.Moved || same.Whiteboard.Path != "inbox/Plan.excalidraw" {
		t.Fatalf("Move(same) = %+v, %v", same, err)
	}
}

func TestDeleteMovesToTrashAndUpdatesIndex(t *testing.T) {
	ctx := context.Background()
	svc, v, _, _ := newBoardService(t, 0)
	created, err := svc.Create(ctx, "whiteboards/Kitchen")
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if _, err := svc.Delete(ctx, "whiteboards/Kitchen", ""); !errors.Is(err, boards.ErrPreconditionRequired) {
		t.Fatalf("Delete without If-Match error = %v, want ErrPreconditionRequired", err)
	}
	stale := `"` + strings.Repeat("0", 64) + `"`
	var conflict *boards.ConflictError
	if _, err := svc.Delete(ctx, "whiteboards/Kitchen", stale); !errors.As(err, &conflict) {
		t.Fatalf("stale Delete error = %v, want ConflictError", err)
	}
	if conflict.ETag != created.ETag {
		t.Fatalf("conflict ETag = %q, want %q", conflict.ETag, created.ETag)
	}

	result, err := svc.Delete(ctx, "whiteboards/Kitchen", created.ETag)
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if !result.Deleted || !strings.HasPrefix(result.TrashPath, ".lewnotes/trash/") {
		t.Fatalf("Delete() = %+v", result)
	}
	if _, err := os.Stat(filepath.Join(v.Root(), filepath.FromSlash("whiteboards/Kitchen.excalidraw"))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("board file still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(v.Root(), filepath.FromSlash(result.TrashPath))); err != nil {
		t.Fatalf("trashed file missing: %v", err)
	}
	if _, _, err := svc.Read(ctx, "whiteboards/Kitchen"); !errors.Is(err, boards.ErrNotFound) {
		t.Fatalf("Read after delete error = %v, want ErrNotFound", err)
	}
	list, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 0 || len(list.Whiteboards) != 0 {
		t.Fatalf("List after delete = %+v", list)
	}
	if _, err := svc.Delete(ctx, "whiteboards/Missing", `"*"`); !errors.Is(err, boards.ErrNotFound) {
		t.Fatalf("Delete(missing) error = %v, want ErrNotFound", err)
	}
}

func TestUpdateTooLargeLeavesFileUntouched(t *testing.T) {
	ctx := context.Background()
	svc, v, _, _ := newBoardService(t, 160)
	if _, err := svc.Create(ctx, "whiteboards/Small"); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	before, err := os.ReadFile(filepath.Join(v.Root(), filepath.FromSlash("whiteboards/Small.excalidraw")))
	if err != nil {
		t.Fatal(err)
	}
	_, etag, err := svc.Read(ctx, "whiteboards/Small")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, "whiteboards/Small", []byte(twoElementScene), etag); !errors.Is(err, boards.ErrBoardTooLarge) {
		t.Fatalf("too-large Update error = %v, want ErrBoardTooLarge", err)
	}
	after, err := os.ReadFile(filepath.Join(v.Root(), filepath.FromSlash("whiteboards/Small.excalidraw")))
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("too-large update changed the file")
	}
}

func TestSyncIndexRebuildsFromFiles(t *testing.T) {
	ctx := context.Background()
	svc, v, ix, _ := newBoardService(t, 0)
	if _, err := svc.Create(ctx, "whiteboards/Kitchen"); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	_, etag, err := svc.Read(ctx, "whiteboards/Kitchen")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, "whiteboards/Kitchen", []byte(twoElementScene), etag); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	before, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := ix.DB().ExecContext(ctx, `DELETE FROM whiteboards`); err != nil {
		t.Fatal(err)
	}
	if wiped, err := svc.List(ctx); err != nil || wiped.Total != 0 {
		t.Fatalf("List() after wipe = %+v, %v", wiped, err)
	}
	if err := svc.SyncIndex(ctx); err != nil {
		t.Fatalf("SyncIndex() error = %v", err)
	}
	after, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Whiteboards) != 1 || after.Total != 1 {
		t.Fatalf("List() after sync = %+v", after)
	}
	if after.Whiteboards[0].Path != before.Whiteboards[0].Path ||
		after.Whiteboards[0].ETag != before.Whiteboards[0].ETag ||
		after.Whiteboards[0].ElementCount != 2 || !after.Whiteboards[0].HasFiles {
		t.Fatalf("synced board = %+v, before = %+v", after.Whiteboards[0], before.Whiteboards[0])
	}

	// A file that disappears is removed on the next sync; an invalid scene is
	// still indexed so list endpoints can report it.
	if err := os.WriteFile(filepath.Join(v.Root(), filepath.FromSlash("whiteboards/Broken.excalidraw")), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(v.Root(), filepath.FromSlash("whiteboards/Kitchen.excalidraw"))); err != nil {
		t.Fatal(err)
	}
	if err := svc.SyncIndex(ctx); err != nil {
		t.Fatalf("SyncIndex() error = %v", err)
	}
	broken, err := svc.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if broken.Total != 1 || broken.Whiteboards[0].Path != "whiteboards/Broken.excalidraw" || broken.Whiteboards[0].ElementCount != 0 {
		t.Fatalf("List() after broken file = %+v", broken)
	}
}

func TestListFromVaultWithoutIndex(t *testing.T) {
	v, err := vault.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.WriteAtomic("whiteboards/B.excalidraw", []byte(twoElementScene), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := v.WriteAtomic("whiteboards/A.excalidraw", []byte(`{"type":"excalidraw","elements":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := boards.New(boards.Options{Vault: v, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	list, err := svc.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if list.Total != 2 || list.Whiteboards[0].Path != "whiteboards/A.excalidraw" || list.Whiteboards[1].ElementCount != 2 || !list.Whiteboards[1].HasFiles {
		t.Fatalf("List() = %+v", list)
	}
}
