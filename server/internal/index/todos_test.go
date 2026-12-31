package index

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func TestTodoRowsReplaceAndSearch(t *testing.T) {
	ctx := context.Background()
	ix := testIndex(t)

	todoRows := []TodoRow{
		{
			FilePath: "todo.md", Line: 4, LineHash: "h1",
			Raw:         "Call plumber +home @errands due:2026-01-12",
			Description: "Call plumber +home @errands due:2026-01-12",
			DueDate:     "2026-01-12",
			Projects:    []string{"home"}, Contexts: []string{"errands"},
			Metadata: map[string]string{"due": "2026-01-12"},
		},
		{
			FilePath: "todo.md", Line: 5, LineHash: "h2",
			Raw:            "x 2026-01-07 2026-01-05 Order cartridge +home",
			Completed:      true,
			CompletionDate: "2026-01-07", CreationDate: "2026-01-05",
			Description: "Order cartridge +home",
			Projects:    []string{"home"},
		},
	}
	gardenRows := []TodoRow{
		{
			FilePath: "todos/garden.md", Line: 4, LineHash: "h3",
			Raw:         "Send invoice +work due:2026-01-01",
			Description: "Send invoice +work due:2026-01-01",
			DueDate:     "2026-01-01",
			Projects:    []string{"work"},
		},
		{
			FilePath: "todos/garden.md", Line: 5, LineHash: "h4",
			Raw:         "Read a book +home +reading @computer",
			Description: "Read a book +home +reading @computer",
			Projects:    []string{"home", "reading"}, Contexts: []string{"computer"},
		},
	}
	if err := ix.ReplaceTodoFile(ctx, "todo.md", todoRows); err != nil {
		t.Fatal(err)
	}
	if err := ix.ReplaceTodoFile(ctx, "todos/garden.md", gardenRows); err != nil {
		t.Fatal(err)
	}
	if count, err := ix.CountTodos(ctx); err != nil || count != 4 {
		t.Fatalf("CountTodos() = %d, %v; want 4", count, err)
	}
	files, err := ix.TodoFilePaths(ctx)
	if err != nil || !reflect.DeepEqual(files, []string{"todo.md", "todos/garden.md"}) {
		t.Fatalf("TodoFilePaths() = %#v, %v", files, err)
	}

	open, total, err := ix.SearchTodos(ctx, TodoSearchFilter{Statuses: []string{"open"}, Today: "2026-01-05"})
	if err != nil || total != 3 || len(open) != 3 {
		t.Fatalf("open search = %d hits, total %d, err %v", len(open), total, err)
	}
	for _, hit := range open {
		if hit.Completed {
			t.Errorf("open hit is completed: %+v", hit)
		}
	}

	done, total, err := ix.SearchTodos(ctx, TodoSearchFilter{Statuses: []string{"done"}})
	if err != nil || total != 1 || len(done) != 1 || done[0].Line != 5 || done[0].CompletionDate != "2026-01-07" {
		t.Fatalf("done search = %+v, total %d, err %v", done, total, err)
	}

	overdue, total, err := ix.SearchTodos(ctx, TodoSearchFilter{Statuses: []string{"overdue"}, Today: "2026-01-05"})
	if err != nil || total != 1 || overdue[0].FilePath != "todos/garden.md" {
		t.Fatalf("overdue search = %+v, total %d, err %v", overdue, total, err)
	}
	if _, total, err = ix.SearchTodos(ctx, TodoSearchFilter{Statuses: []string{"overdue"}, Today: "2026-01-01"}); err != nil || total != 0 {
		t.Errorf("overdue on due date = %d, %v; want 0", total, err)
	}

	home, total, err := ix.SearchTodos(ctx, TodoSearchFilter{Projects: []string{"home"}})
	if err != nil || total != 3 {
		t.Fatalf("project search = %d hits, total %d, err %v", len(home), total, err)
	}
	homeOpen, total, err := ix.SearchTodos(ctx, TodoSearchFilter{Statuses: []string{"open"}, Projects: []string{"home"}})
	if err != nil || total != 2 || len(homeOpen) != 2 {
		t.Fatalf("open home search = %d hits, total %d, err %v", len(homeOpen), total, err)
	}
	errands, total, err := ix.SearchTodos(ctx, TodoSearchFilter{Contexts: []string{"errands"}})
	if err != nil || total != 1 || errands[0].Projects[0] != "home" || errands[0].Metadata["due"] != "2026-01-12" {
		t.Fatalf("context search = %+v, total %d, err %v", errands, total, err)
	}
	notWork, total, err := ix.SearchTodos(ctx, TodoSearchFilter{NegProjects: []string{"work"}})
	if err != nil || total != 3 || len(notWork) != 3 {
		t.Fatalf("negated project search = %d hits, total %d, err %v", len(notWork), total, err)
	}
	notComputer, total, err := ix.SearchTodos(ctx, TodoSearchFilter{NegContexts: []string{"computer"}})
	if err != nil || total != 3 {
		t.Fatalf("negated context search = %d, total %d, err %v", len(notComputer), total, err)
	}

	text, total, err := ix.SearchTodos(ctx, TodoSearchFilter{Match: `"plumber"*`})
	if err != nil || total != 1 || len(text) != 1 {
		t.Fatalf("text search = %d hits, total %d, err %v", len(text), total, err)
	}
	if !strings.Contains(text[0].Snippet, "<mark>plumber</mark>") {
		t.Errorf("snippet = %q, want highlighted term", text[0].Snippet)
	}
	combined, total, err := ix.SearchTodos(ctx, TodoSearchFilter{Match: `"book"*`, Projects: []string{"home"}})
	if err != nil || total != 1 || combined[0].FilePath != "todos/garden.md" {
		t.Fatalf("combined text+project search = %+v, total %d, err %v", combined, total, err)
	}
	prefixed, total, err := ix.SearchTodos(ctx, TodoSearchFilter{PathPrefix: "todos/"})
	if err != nil || total != 2 {
		t.Fatalf("path prefix search = %d, total %d, err %v", len(prefixed), total, err)
	}
	page, total, err := ix.SearchTodos(ctx, TodoSearchFilter{Statuses: []string{"open"}, Limit: 1, Offset: 1})
	if err != nil || total != 3 || len(page) != 1 {
		t.Fatalf("paged search = %d hits, total %d, err %v", len(page), total, err)
	}
	if _, _, err := ix.SearchTodos(ctx, TodoSearchFilter{Statuses: []string{"bogus"}}); err == nil {
		t.Error("unknown status error = nil, want error")
	}

	// Replacing one file removes its old lines and keeps the other file intact.
	if err := ix.ReplaceTodoFile(ctx, "todo.md", todoRows[1:]); err != nil {
		t.Fatal(err)
	}
	if count, err := ix.CountTodos(ctx); err != nil || count != 3 {
		t.Fatalf("count after replace = %d, %v; want 3", count, err)
	}
	if _, total, err := ix.SearchTodos(ctx, TodoSearchFilter{Projects: []string{"home"}}); err != nil || total != 2 {
		t.Fatalf("home count after replace = %d, %v; want 2", total, err)
	}
	if err := ix.DeleteTodoFile(ctx, "todos/garden.md"); err != nil {
		t.Fatal(err)
	}
	if count, err := ix.CountTodos(ctx); err != nil || count != 1 {
		t.Fatalf("count after delete = %d, %v; want 1", count, err)
	}
	if files, err := ix.TodoFilePaths(ctx); err != nil || !reflect.DeepEqual(files, []string{"todo.md"}) {
		t.Fatalf("TodoFilePaths() after delete = %#v, %v", files, err)
	}
}

func TestAttachmentRowsLifecycle(t *testing.T) {
	ctx := context.Background()
	ix := testIndex(t)

	rows := []AttachmentRow{
		{Path: "attachments/a.png", SHA256: "aaa", Size: 10, MIME: "image/png", Mtime: 100},
		{Path: "attachments/b.png", SHA256: "bbb", Size: 20, MIME: "image/png", Mtime: 200},
	}
	for _, row := range rows {
		if err := ix.UpsertAttachment(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	listed, err := ix.ListAttachments(ctx)
	if err != nil || !reflect.DeepEqual(listed, rows) {
		t.Fatalf("ListAttachments() = %+v, %v", listed, err)
	}
	if err := ix.UpsertAttachment(ctx, AttachmentRow{Path: rows[0].Path, SHA256: "ccc", Size: 11, MIME: "image/png", Mtime: 150}); err != nil {
		t.Fatal(err)
	}
	if err := ix.DeleteAttachment(ctx, rows[1].Path); err != nil {
		t.Fatal(err)
	}
	listed, err = ix.ListAttachments(ctx)
	if err != nil || len(listed) != 1 || listed[0].SHA256 != "ccc" || listed[0].Size != 11 || listed[0].Mtime != 150 {
		t.Fatalf("ListAttachments() after update/delete = %+v, %v", listed, err)
	}
}
