package attachments

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/caleblewallen/lewnotes/server/internal/events"
	"github.com/caleblewallen/lewnotes/server/internal/index"
	"github.com/caleblewallen/lewnotes/server/internal/notes"
	"github.com/caleblewallen/lewnotes/server/internal/vault"
)

var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDRfake-image-data")

func newAttachmentFixture(t *testing.T, opts Options) (*Service, *vault.Vault, *notes.Service, *index.Index) {
	t.Helper()
	v, err := vault.Open(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := index.Open(filepath.Join(t.TempDir(), "lewnotes.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ix.Close() })
	opts.Vault = v
	if opts.Index == nil {
		opts.Index = ix
	}
	hub := events.New(events.Options{Buffer: 10})
	noteSvc := notes.New(notes.Options{Vault: v, Index: ix, Events: hub})
	if opts.Events == nil {
		opts.Events = hub
	}
	return New(opts), v, noteSvc, ix
}

func TestUploadCollisionsAndListOrphans(t *testing.T) {
	svc, v, noteSvc, _ := newAttachmentFixture(t, Options{})
	ctx := context.Background()

	first, err := svc.Upload(ctx, bytes.NewReader(pngBytes), "../Kitchen Sketch.png", "notes/kitchen")
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	if first.Path != "attachments/notes/kitchen/Kitchen Sketch.png" {
		t.Fatalf("path = %q", first.Path)
	}
	if first.MIME != "image/png" || first.Size != int64(len(pngBytes)) || len(first.SHA256) != 64 {
		t.Fatalf("attachment = %+v", first)
	}
	if first.Markdown != "![["+first.Path+"]]" {
		t.Errorf("markdown = %q", first.Markdown)
	}
	got, _, err := v.Read(first.Path)
	if err != nil || !bytes.Equal(got, pngBytes) {
		t.Fatalf("stored bytes = %q err=%v", got, err)
	}

	second, err := svc.Upload(ctx, bytes.NewReader(pngBytes), "Kitchen Sketch.png", "notes/kitchen")
	if err != nil {
		t.Fatalf("second Upload() error = %v", err)
	}
	if second.Path != "attachments/notes/kitchen/Kitchen Sketch-1.png" {
		t.Errorf("collision path = %q", second.Path)
	}

	// Unreferenced uploads are orphans.
	all, err := svc.List(ctx, nil)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if all.Total != 2 || !all.Attachments[0].Orphaned || !all.Attachments[1].Orphaned {
		t.Fatalf("initial list = %+v", all)
	}

	// A note embedding the attachment clears the orphan state.
	note, err := noteSvc.Create(ctx, notes.CreateInput{
		Path:    "inbox/Kitchen.md",
		Content: "# Kitchen\n\n![[attachments/notes/kitchen/Kitchen Sketch.png]]\n",
	})
	if err != nil {
		t.Fatalf("Create note error = %v", err)
	}
	orphansOnly := true
	orphans, err := svc.List(ctx, &orphansOnly)
	if err != nil || orphans.Total != 1 || orphans.Attachments[0].Path != second.Path {
		t.Fatalf("orphan filter = %+v err=%v", orphans, err)
	}
	referencedOnly := false
	referenced, err := svc.List(ctx, &referencedOnly)
	if err != nil || referenced.Total != 1 || referenced.Attachments[0].Path != first.Path {
		t.Fatalf("referenced filter = %+v err=%v", referenced, err)
	}

	// Deleting the note leaves the attachment file and makes it orphaned again.
	if _, err := noteSvc.Delete(ctx, note.ID, note.ETag); err != nil {
		t.Fatalf("Delete note error = %v", err)
	}
	if _, _, err := v.Read(first.Path); err != nil {
		t.Fatalf("attachment removed with note: %v", err)
	}
	all, err = svc.List(ctx, nil)
	if err != nil || all.Total != 2 || !all.Attachments[0].Orphaned || !all.Attachments[1].Orphaned {
		t.Fatalf("post-delete list = %+v err=%v", all, err)
	}
}

func TestUploadHashedStrategy(t *testing.T) {
	svc, _, _, _ := newAttachmentFixture(t, Options{NameStrategy: "hashed"})
	result, err := svc.Upload(context.Background(), bytes.NewReader(pngBytes), "Sketch.PNG", "")
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}
	want := "attachments/" + result.SHA256[:12] + "-sketch.PNG"
	if result.Path != want {
		t.Errorf("path = %q, want %q", result.Path, want)
	}
}

func TestUploadLimitsAndValidation(t *testing.T) {
	svc, v, _, _ := newAttachmentFixture(t, Options{MaxBytes: 4})
	ctx := context.Background()

	if _, err := svc.Upload(ctx, bytes.NewReader(pngBytes), "large.png", ""); !errors.Is(err, ErrTooLarge) {
		t.Errorf("oversized err = %v, want ErrTooLarge", err)
	}

	unrestricted, _, _, _ := newAttachmentFixture(t, Options{MaxBytes: 1024})
	binary := []byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0xff, 0xfe}
	if _, err := unrestricted.Upload(ctx, bytes.NewReader(binary), "blob.bin", ""); !errors.Is(err, ErrUnsupportedMIME) {
		t.Errorf("binary upload err = %v, want ErrUnsupportedMIME", err)
	}

	if _, err := unrestricted.Upload(ctx, strings.NewReader("hello"), "note.txt", "../outside"); !errors.Is(err, ErrInvalidName) {
		t.Errorf("traversal folder err = %v, want ErrInvalidName", err)
	}
	if _, err := unrestricted.Upload(ctx, strings.NewReader("hello"), "note.txt", ".hidden"); !errors.Is(err, ErrInvalidName) {
		t.Errorf("hidden folder err = %v, want ErrInvalidName", err)
	}
	if _, _, err := v.Read("outside/note.txt"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("file was written outside attachments: %v", err)
	}
}

func TestAttachmentIndexRebuildsAndSyncs(t *testing.T) {
	ctx := context.Background()
	svc, v, noteSvc, _ := newAttachmentFixture(t, Options{})

	first, err := svc.Upload(ctx, bytes.NewReader(pngBytes), "Kitchen Sketch.png", "notes/kitchen")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Upload(ctx, bytes.NewReader(pngBytes), "Second.png", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := noteSvc.Create(ctx, notes.CreateInput{
		Path:    "inbox/Kitchen.md",
		Content: "# Kitchen\n\n" + first.Markdown + "\n",
	}); err != nil {
		t.Fatal(err)
	}
	before, err := svc.List(ctx, nil)
	if err != nil || before.Total != 2 || before.Attachments[0].Orphaned == before.Attachments[1].Orphaned {
		t.Fatalf("before list = %+v, err %v", before, err)
	}

	// A fresh database with a fresh service must rebuild the same metadata
	// and orphan state by scanning the vault.
	freshIx, err := index.Open(filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = freshIx.Close() })
	freshSvc := New(Options{Vault: v, Index: freshIx})
	scanner := index.NewScanner(v, freshIx, slog.New(slog.NewTextHandler(io.Discard, nil)))
	scanner.AddPostScan(freshSvc.SyncIndex)
	if _, err := scanner.Run(ctx, true); err != nil {
		t.Fatalf("scanner.Run() error = %v", err)
	}
	after, err := freshSvc.List(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("rebuilt attachment list differs:\nbefore = %+v\nafter  = %+v", before, after)
	}

	// Upload updates the index immediately on the fresh service.
	if _, err := freshSvc.Upload(ctx, bytes.NewReader(pngBytes), "Third.png", ""); err != nil {
		t.Fatal(err)
	}
	if listed, err := freshSvc.List(ctx, nil); err != nil || listed.Total != 3 {
		t.Fatalf("after upload list = %+v, err %v", listed, err)
	}

	// A file dropped into the folder appears on sync; removing it drops the row.
	if err := v.WriteAtomic("attachments/direct.png", pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := freshSvc.SyncIndex(ctx); err != nil {
		t.Fatalf("SyncIndex() error = %v", err)
	}
	if listed, err := freshSvc.List(ctx, nil); err != nil || listed.Total != 4 {
		t.Fatalf("after direct write list = %+v, err %v", listed, err)
	}
	if err := os.Remove(filepath.Join(v.Root(), "attachments", "direct.png")); err != nil {
		t.Fatal(err)
	}
	if err := freshSvc.SyncIndex(ctx); err != nil {
		t.Fatalf("second SyncIndex() error = %v", err)
	}
	listed, err := freshSvc.List(ctx, nil)
	if err != nil || listed.Total != 3 {
		t.Fatalf("after direct remove list = %+v, err %v", listed, err)
	}
	for _, item := range listed.Attachments {
		if item.Path == "attachments/direct.png" {
			t.Errorf("removed direct.png still listed")
		}
	}
}

func TestAttachmentInfoAndDeleteLifecycle(t *testing.T) {
	ctx := context.Background()
	svc, v, _, _ := newAttachmentFixture(t, Options{})

	uploaded, err := svc.Upload(ctx, bytes.NewReader(pngBytes), "Sketch.png", "notes")
	if err != nil {
		t.Fatal(err)
	}
	info, err := svc.Info(ctx, uploaded.Path)
	if err != nil {
		t.Fatalf("Info() error = %v", err)
	}
	if info.Path != uploaded.Path || info.ETag != notes.ETag(pngBytes) {
		t.Fatalf("Info() = %+v", info)
	}
	if _, err := svc.Delete(ctx, uploaded.Path, ""); !errors.Is(err, ErrPreconditionRequired) {
		t.Errorf("missing If-Match err = %v, want ErrPreconditionRequired", err)
	}
	var conflict *ConflictError
	if _, err := svc.Delete(ctx, uploaded.Path, `"stale"`); !errors.As(err, &conflict) || conflict.ETag != info.ETag {
		t.Errorf("stale delete err = %v, conflict = %+v", err, conflict)
	}
	if _, err := svc.Info(ctx, "inbox/Kitchen.md"); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("note Info() err = %v, want ErrInvalidPath", err)
	}
	if _, err := svc.Delete(ctx, "inbox/Kitchen.md", `"x"`); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("note Delete() err = %v, want ErrInvalidPath", err)
	}
	if _, err := svc.Info(ctx, "attachments/notes"); !errors.Is(err, ErrNotFound) {
		t.Errorf("directory Info() err = %v, want ErrNotFound", err)
	}

	result, err := svc.Delete(ctx, uploaded.Path, info.ETag)
	if err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if !result.Deleted || result.Path != uploaded.Path || !strings.HasPrefix(result.TrashPath, ".lewnotes/trash/") {
		t.Fatalf("Delete() = %+v", result)
	}
	if _, _, err := v.Read(uploaded.Path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("deleted file still readable: %v", err)
	}
	entries, err := v.ListTrash()
	if err != nil || len(entries) != 1 || entries[0].OriginalPath != uploaded.Path || entries[0].IsDir {
		t.Fatalf("trash entries = %+v, err = %v", entries, err)
	}
	listed, err := svc.List(ctx, nil)
	if err != nil || listed.Total != 0 {
		t.Fatalf("list after delete = %+v, err = %v", listed, err)
	}
	if _, err := svc.Info(ctx, uploaded.Path); !errors.Is(err, ErrNotFound) {
		t.Errorf("Info() after delete err = %v, want ErrNotFound", err)
	}
}
