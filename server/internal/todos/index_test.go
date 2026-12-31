package todos

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/caleblewallen/lewnotes/server/internal/events"
	"github.com/caleblewallen/lewnotes/server/internal/index"
	"github.com/caleblewallen/lewnotes/server/internal/notes"
	"github.com/caleblewallen/lewnotes/server/internal/vault"
)

func testBoolPtr(value bool) *bool    { return &value }
func testStrPtr(value string) *string { return &value }

func newIndexedTodoFixture(t *testing.T) (*Service, *vault.Vault, *notes.Service, *index.Index) {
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
	hub := events.New(events.Options{Buffer: 100})
	noteSvc := notes.New(notes.Options{Vault: v, Index: ix, Events: hub})
	svc := New(Options{
		Vault:  v,
		Notes:  noteSvc,
		Index:  ix,
		Events: hub,
		Now:    func() time.Time { return time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC) },
	})
	return svc, v, noteSvc, ix
}

func TestTodoIndexTracksServiceMutations(t *testing.T) {
	svc, _, noteSvc, ix := newIndexedTodoFixture(t)
	ctx := context.Background()

	first, etag, err := svc.Add(ctx, AddInput{File: "todo.md", Text: "Call plumber +home @errands due:2026-12-30"}, "")
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	hits, total, err := ix.SearchTodos(ctx, index.TodoSearchFilter{Statuses: []string{"open"}})
	if err != nil || total != 1 || len(hits) != 1 || hits[0].Raw != first.Raw || hits[0].Line != first.Line {
		t.Fatalf("after add: hits = %+v, total %d, err %v", hits, total, err)
	}

	patched, etag2, err := svc.Patch(ctx, PatchInput{
		File:        "todo.md",
		Line:        first.Line,
		LineHash:    first.LineHash,
		Set:         Set{Completed: testBoolPtr(true), Due: testStrPtr("2026-12-31")},
		AddContexts: []string{"office"},
	}, etag)
	if err != nil {
		t.Fatalf("Patch() error = %v", err)
	}
	if _, total, err := ix.SearchTodos(ctx, index.TodoSearchFilter{Statuses: []string{"open"}}); err != nil || total != 0 {
		t.Errorf("open after patch = %d, %v; want 0", total, err)
	}
	done, total, err := ix.SearchTodos(ctx, index.TodoSearchFilter{Statuses: []string{"done"}, Contexts: []string{"office"}})
	if err != nil || total != 1 || !done[0].Completed || done[0].DueDate != "2026-12-31" || done[0].LineHash != patched.LineHash {
		t.Fatalf("done after patch = %+v, total %d, err %v", done, total, err)
	}

	second, gardenETag, err := svc.Add(ctx, AddInput{File: "todos/garden.md", Text: "Buy seeds +garden"}, "")
	if err != nil {
		t.Fatalf("Add(garden) error = %v", err)
	}
	if count, err := ix.CountTodos(ctx); err != nil || count != 2 {
		t.Fatalf("CountTodos() = %d, %v; want 2", count, err)
	}

	moved, err := svc.Move(ctx, MoveInput{
		File:     "todo.md",
		Line:     first.Line,
		LineHash: patched.LineHash,
		ToFile:   "todos/garden.md",
		ToETag:   gardenETag,
	}, etag2)
	if err != nil {
		t.Fatalf("Move() error = %v", err)
	}
	files, err := ix.TodoFilePaths(ctx)
	if err != nil || !reflect.DeepEqual(files, []string{"todos/garden.md"}) {
		t.Fatalf("TodoFilePaths() = %#v, %v; want only todos/garden.md", files, err)
	}
	done, total, err = ix.SearchTodos(ctx, index.TodoSearchFilter{Statuses: []string{"done"}})
	if err != nil || total != 1 || done[0].FilePath != "todos/garden.md" || done[0].Line != moved.Todo.Line {
		t.Fatalf("done after move = %+v, total %d, err %v", done, total, err)
	}
	_ = second

	// Editing the todo file through the notes service refreshes todo rows too.
	note, err := noteSvc.ReadByPath(ctx, "todos/garden.md")
	if err != nil {
		t.Fatal(err)
	}
	content := strings.Replace(note.Content, "Buy seeds +garden", "Buy bulbs +garden @market", 1)
	if content == note.Content {
		t.Fatal("test fixture did not contain the line to replace")
	}
	if _, err := noteSvc.Update(ctx, note.ID, []byte(content), note.ETag); err != nil {
		t.Fatalf("Update(todo note) error = %v", err)
	}
	open, total, err := ix.SearchTodos(ctx, index.TodoSearchFilter{Statuses: []string{"open"}, Projects: []string{"garden"}})
	if err != nil || total != 1 || !strings.Contains(open[0].Raw, "Buy bulbs") || len(open[0].Contexts) != 1 || open[0].Contexts[0] != "market" {
		t.Fatalf("open after note edit = %+v, total %d, err %v", open, total, err)
	}
	if _, total, err := ix.SearchTodos(ctx, index.TodoSearchFilter{Match: `"seeds"*`}); err != nil || total != 0 {
		t.Errorf("old text search = %d, %v; want 0", total, err)
	}
	if hits, total, err := ix.SearchTodos(ctx, index.TodoSearchFilter{Match: `"bulbs"*`}); err != nil || total != 1 || len(hits) != 1 {
		t.Errorf("new text search = %+v, total %d, err %v", hits, total, err)
	}
}

func TestTodoSearchFiltersAndPagination(t *testing.T) {
	svc, _, _, _ := newIndexedTodoFixture(t)
	ctx := context.Background()

	lines := []string{
		"(A) 2026-12-01 Fix sink +home @errands due:2026-12-10",
		"x 2026-12-02 2026-12-01 Order part +home",
		"Write report +work @computer due:2027-01-05",
		"Read book +home +reading @computer",
	}
	etag := ""
	for i, line := range lines {
		_, next, err := svc.Add(ctx, AddInput{File: "todo.md", Text: line}, etag)
		if err != nil {
			t.Fatalf("Add(%d) error = %v", i, err)
		}
		etag = next
	}

	cases := []struct {
		name   string
		filter SearchFilter
		total  int
	}{
		{"open", SearchFilter{Statuses: []string{"open"}}, 3},
		{"done", SearchFilter{Statuses: []string{"done"}}, 1},
		{"overdue", SearchFilter{Statuses: []string{"overdue"}}, 1},
		{"neg done", SearchFilter{NegStatuses: []string{"done"}}, 3},
		{"project home", SearchFilter{Projects: []string{"home"}}, 3},
		{"open project home", SearchFilter{Statuses: []string{"open"}, Projects: []string{"home"}}, 2},
		{"context computer", SearchFilter{Contexts: []string{"computer"}}, 2},
		{"neg project work", SearchFilter{NegProjects: []string{"work"}}, 3},
		{"neg context computer", SearchFilter{NegContexts: []string{"computer"}}, 2},
		{"text sink", SearchFilter{Text: `"sink"*`}, 1},
		{"text book + context", SearchFilter{Text: `"book"*`, Contexts: []string{"computer"}}, 1},
	}
	for _, tc := range cases {
		result, err := svc.Search(ctx, tc.filter)
		if err != nil {
			t.Errorf("%s: Search() error = %v", tc.name, err)
			continue
		}
		if result.Total != tc.total || len(result.Hits) != tc.total {
			t.Errorf("%s: total = %d, hits = %d; want %d", tc.name, result.Total, len(result.Hits), tc.total)
		}
	}

	overdue, err := svc.Search(ctx, SearchFilter{Statuses: []string{"overdue"}})
	if err != nil || len(overdue.Hits) != 1 || overdue.Hits[0].Line != 4 || overdue.Hits[0].Fields.Due != "2026-12-10" {
		t.Fatalf("overdue hit = %+v, err %v", overdue.Hits, err)
	}
	if overdue.Hits[0].Fields.Priority != "A" {
		t.Errorf("overdue priority = %q, want A", overdue.Hits[0].Fields.Priority)
	}

	text, err := svc.Search(ctx, SearchFilter{Text: `"sink"*`})
	if err != nil || len(text.Hits) != 1 || !strings.Contains(text.Hits[0].Snippet, "<mark>sink</mark>") {
		t.Fatalf("text hit = %+v, err %v", text.Hits, err)
	}

	page, err := svc.Search(ctx, SearchFilter{Statuses: []string{"open"}, Limit: 2})
	if err != nil || page.Total != 3 || len(page.Hits) != 2 {
		t.Fatalf("first page = %d hits, total %d, err %v", len(page.Hits), page.Total, err)
	}
	second, err := svc.Search(ctx, SearchFilter{Statuses: []string{"open"}, Limit: 2, Offset: 2})
	if err != nil || second.Total != 3 || len(second.Hits) != 1 {
		t.Fatalf("second page = %d hits, total %d, err %v", len(second.Hits), second.Total, err)
	}
	if page.Hits[0].Line == second.Hits[0].Line && page.Hits[1].Line == second.Hits[0].Line {
		t.Errorf("second page repeated a first-page line: %+v", second.Hits)
	}
	if _, err := svc.Search(ctx, SearchFilter{Statuses: []string{"bogus"}}); err == nil {
		t.Error("unknown status error = nil, want error")
	}
}

func TestTodoIndexRebuildsAfterDatabaseLoss(t *testing.T) {
	svc, v, _, _ := newIndexedTodoFixture(t)
	ctx := context.Background()

	_, etag, err := svc.Add(ctx, AddInput{File: "todo.md", Text: "Call plumber +home @errands due:2026-12-30"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.Add(ctx, AddInput{File: "todo.md", Text: "Read book +home @" + "computer"}, etag); err != nil {
		t.Fatal(err)
	}
	before, err := svc.Search(ctx, SearchFilter{Statuses: []string{"open"}})
	if err != nil || before.Total != 2 {
		t.Fatalf("before rebuild = %+v, err %v", before, err)
	}

	freshIx, err := index.Open(filepath.Join(t.TempDir(), "fresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = freshIx.Close() })
	freshNotes := notes.New(notes.Options{Vault: v, Index: freshIx})
	freshSvc := New(Options{Vault: v, Notes: freshNotes, Index: freshIx, Now: svc.now})
	scanner := index.NewScanner(v, freshIx, slog.New(slog.NewTextHandler(io.Discard, nil)))
	scanner.AddPostScan(freshSvc.SyncIndex)
	if _, err := scanner.Run(ctx, true); err != nil {
		t.Fatalf("scanner.Run() error = %v", err)
	}

	after, err := freshSvc.Search(ctx, SearchFilter{Statuses: []string{"open"}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Errorf("rebuilt search differs:\nbefore = %+v\nafter  = %+v", before, after)
	}

	// Rows for a file that no longer exists are removed by the sync hook.
	if err := freshIx.ReplaceTodoFile(ctx, "old.md", []index.TodoRow{{FilePath: "old.md", Line: 4, LineHash: "h", Raw: "Old"}}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(v.Root(), "todo.md")); err != nil {
		t.Fatal(err)
	}
	if err := freshSvc.SyncIndex(ctx); err != nil {
		t.Fatalf("SyncIndex() error = %v", err)
	}
	if count, err := freshIx.CountTodos(ctx); err != nil || count != 0 {
		t.Errorf("CountTodos() after removal = %d, %v; want 0", count, err)
	}
}
