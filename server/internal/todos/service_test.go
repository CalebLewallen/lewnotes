package todos

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/caleblewallen/lewnotes/server/internal/events"
	"github.com/caleblewallen/lewnotes/server/internal/index"
	"github.com/caleblewallen/lewnotes/server/internal/notes"
	"github.com/caleblewallen/lewnotes/server/internal/vault"
)

const testTodoID = "01ARZ3NDEKTSV4RRFFQ69G5FAV"

func newTodoFixture(t *testing.T) (*Service, *vault.Vault, *notes.Service) {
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
	return svc, v, noteSvc
}

func TestAddListAndFilters(t *testing.T) {
	svc, v, noteSvc := newTodoFixture(t)
	ctx := context.Background()

	first, etag, err := svc.Add(ctx, AddInput{File: "todo.md", Text: "Call plumber +home @errands due:2026-01-12"}, "")
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if first.Path != "todo.md" || first.Line != 4 || first.Raw != "Call plumber +home @errands due:2026-01-12" {
		t.Fatalf("first item = %+v", first)
	}
	if first.Fields.Due != "2026-01-12" || len(first.Fields.Projects) != 1 || first.Fields.Projects[0] != "home" {
		t.Fatalf("first fields = %+v", first.Fields)
	}
	data, _, err := v.Read("todo.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "---\nid: ") || !strings.HasSuffix(string(data), first.Raw+"\n") {
		t.Fatalf("todo.md = %q", data)
	}
	// The file is indexed as a note so it can be fetched by path/ETag.
	if _, err := noteSvc.ReadByPath(ctx, "todo.md"); err != nil {
		t.Fatalf("todo.md not indexed as note: %v", err)
	}

	// Existing files require the current ETag.
	if _, _, err := svc.Add(ctx, AddInput{File: "todo.md", Text: "Second task +work @computer"}, ""); !errors.Is(err, notes.ErrPreconditionRequired) {
		t.Fatalf("Add without If-Match error = %v, want ErrPreconditionRequired", err)
	}
	if _, _, err := svc.Add(ctx, AddInput{File: "todo.md", Text: "Second task +work @computer"}, `"stale"`); err == nil {
		t.Fatal("Add with stale If-Match succeeded")
	} else {
		var conflict *notes.ConflictError
		if !errors.As(err, &conflict) {
			t.Fatalf("stale Add error = %T %v, want ConflictError", err, err)
		}
	}

	second, etag2, err := svc.Add(ctx, AddInput{File: "todo.md", Text: "Second task +work @computer"}, etag)
	if err != nil {
		t.Fatalf("Add second error = %v", err)
	}
	if second.Line != 5 {
		t.Errorf("second line = %d, want 5", second.Line)
	}
	third, _, err := svc.Add(ctx, AddInput{File: "todos/projects/garden.md", Text: "(A) 2026-01-05 Buy seeds +garden due:2026-02-01  "}, "")
	if err != nil {
		t.Fatalf("Add third error = %v", err)
	}
	if third.Line != 4 || third.Raw != "(A) 2026-01-05 Buy seeds +garden due:2026-02-01" {
		t.Errorf("third item = %+v", third)
	}

	// Non-matching files are rejected; multi-line text is rejected.
	if _, _, err := svc.Add(ctx, AddInput{File: "random.md", Text: "Nope"}, ""); !errors.Is(err, ErrInvalidFile) {
		t.Errorf("Add random.md err = %v, want ErrInvalidFile", err)
	}
	if _, _, err := svc.Add(ctx, AddInput{File: "todo.md", Text: "one\ntwo"}, etag2); !errors.Is(err, ErrInvalidTodo) {
		t.Errorf("Add multiline err = %v, want ErrInvalidTodo", err)
	}

	all, err := svc.List(ctx, ListFilter{Status: "all"})
	if err != nil {
		t.Fatalf("List all error = %v", err)
	}
	if all.Total != 3 || len(all.Todos) != 3 {
		t.Fatalf("List all = %+v", all)
	}
	open, err := svc.List(ctx, ListFilter{})
	if err != nil || open.Total != 3 {
		t.Fatalf("List default = %+v err=%v", open, err)
	}
	home, err := svc.List(ctx, ListFilter{Project: "+home"})
	if err != nil || home.Total != 1 || home.Todos[0].Path != "todo.md" {
		t.Fatalf("List project = %+v err=%v", home, err)
	}
	errands, err := svc.List(ctx, ListFilter{Context: "@errands"})
	if err != nil || errands.Total != 1 {
		t.Fatalf("List context = %+v err=%v", errands, err)
	}
	priority, err := svc.List(ctx, ListFilter{Priority: "a"})
	if err != nil || priority.Total != 1 || priority.Todos[0].Path != "todos/projects/garden.md" {
		t.Fatalf("List priority = %+v err=%v", priority, err)
	}
	due, err := svc.List(ctx, ListFilter{DueBefore: "2026-02-01"})
	if err != nil || due.Total != 1 || due.Todos[0].Raw != first.Raw {
		t.Fatalf("List due_before = %+v err=%v", due, err)
	}
	query, err := svc.List(ctx, ListFilter{Query: "PLUMBER"})
	if err != nil || query.Total != 1 {
		t.Fatalf("List q = %+v err=%v", query, err)
	}
	oneFile, err := svc.List(ctx, ListFilter{File: "todos/projects/garden.md", Status: "all"})
	if err != nil || oneFile.Total != 1 {
		t.Fatalf("List file = %+v err=%v", oneFile, err)
	}
	if _, err := svc.List(ctx, ListFilter{Status: "bogus"}); !errors.Is(err, ErrInvalidQuery) {
		t.Errorf("List bad status err = %v, want ErrInvalidQuery", err)
	}

	// Add above the first line after frontmatter.
	above, _, err := svc.Add(ctx, AddInput{File: "todo.md", Text: "Top task", Above: true}, etag2)
	if err != nil {
		t.Fatalf("Add above error = %v", err)
	}
	if above.Line != 4 {
		t.Errorf("above line = %d, want 4", above.Line)
	}
	afterAbove, err := svc.List(ctx, ListFilter{File: "todo.md", Status: "all"})
	if err != nil {
		t.Fatal(err)
	}
	if len(afterAbove.Todos) != 3 || afterAbove.Todos[0].Raw != "Top task" || afterAbove.Todos[1].Raw != first.Raw {
		t.Errorf("order after above = %+v", afterAbove.Todos)
	}
}

func TestPatchByteFidelityAndConflicts(t *testing.T) {
	svc, v, noteSvc := newTodoFixture(t)
	ctx := context.Background()

	line := "(A) 2026-01-05  Fix the sink  +home @errands due:2026-01-12   rec:1w\t "
	initial := "---\nid: " + testTodoID + "\n---\n" + line + "\n"
	if err := v.WriteAtomic("todo.md", []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := noteSvc.ReindexFile(ctx, "todo.md"); err != nil {
		t.Fatal(err)
	}
	list, err := svc.List(ctx, ListFilter{Status: "all"})
	if err != nil || list.Total != 1 {
		t.Fatalf("List = %+v err=%v", list, err)
	}
	item := list.Todos[0]
	etag := notes.ETag([]byte(initial))

	// Change due: only the due token bytes move.
	updated, etag2, err := svc.Patch(ctx, PatchInput{
		File: "todo.md", Line: item.Line, LineHash: item.LineHash,
		Set: Set{Due: strPtr("2026-02-01")},
	}, etag)
	if err != nil {
		t.Fatalf("Patch due error = %v", err)
	}
	wantDue := "(A) 2026-01-05  Fix the sink  +home @errands due:2026-02-01   rec:1w\t "
	if updated.Raw != wantDue {
		t.Errorf("raw after due = %q, want %q", updated.Raw, wantDue)
	}
	data, _, _ := v.Read("todo.md")
	if string(data) != "---\nid: "+testTodoID+"\n---\n"+wantDue+"\n" {
		t.Errorf("file after due = %q", data)
	}
	if etag2 == etag {
		t.Error("etag did not change")
	}

	// A stale line hash is a conflict with current candidates.
	_, _, err = svc.Patch(ctx, PatchInput{
		File: "todo.md", Line: item.Line, LineHash: item.LineHash,
		Set: Set{Completed: boolPtr(true)},
	}, etag2)
	var conflict *LineConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("stale line hash error = %T %v, want LineConflictError", err, err)
	}
	if len(conflict.Candidates) != 1 || conflict.Candidates[0].Line != item.Line {
		t.Errorf("candidates = %+v", conflict.Candidates)
	}

	// If-Match is still mandatory.
	if _, _, err := svc.Patch(ctx, PatchInput{
		File: "todo.md", Line: item.Line, Set: Set{Priority: strPtr("B")},
	}, ""); !errors.Is(err, notes.ErrPreconditionRequired) {
		t.Errorf("Patch without If-Match err = %v, want ErrPreconditionRequired", err)
	}

	// Complete: prepend x <today> and strip priority; all other bytes survive.
	done, etag3, err := svc.Patch(ctx, PatchInput{
		File: "todo.md", Line: updated.Line, LineHash: updated.LineHash,
		Set: Set{Completed: boolPtr(true)},
	}, etag2)
	if err != nil {
		t.Fatalf("Patch complete error = %v", err)
	}
	wantDone := "x 2026-12-23 2026-01-05  Fix the sink  +home @errands due:2026-02-01   rec:1w\t "
	if done.Raw != wantDone {
		t.Errorf("raw after complete = %q, want %q", done.Raw, wantDone)
	}
	if done.Fields.Metadata["rec"] != "1w" {
		t.Errorf("unknown metadata lost: %+v", done.Fields.Metadata)
	}

	// Completed lines are excluded from the default open list.
	open, err := svc.List(ctx, ListFilter{})
	if err != nil || open.Total != 0 {
		t.Errorf("open list after complete = %+v err=%v", open, err)
	}
	doneList, err := svc.List(ctx, ListFilter{Status: "done"})
	if err != nil || doneList.Total != 1 {
		t.Errorf("done list = %+v err=%v", doneList, err)
	}

	// Un-complete removes only the marker and completion date.
	undone, _, err := svc.Patch(ctx, PatchInput{
		File: "todo.md", Line: done.Line, LineHash: done.LineHash,
		Set: Set{Completed: boolPtr(false), Priority: strPtr("B")},
	}, etag3)
	if err != nil {
		t.Fatalf("Patch undo error = %v", err)
	}
	wantUndone := "(B) 2026-01-05  Fix the sink  +home @errands due:2026-02-01   rec:1w\t "
	if undone.Raw != wantUndone {
		t.Errorf("raw after undo = %q, want %q", undone.Raw, wantUndone)
	}

	projects, err := svc.Projects(ctx)
	if err != nil || len(projects) != 1 || projects[0].Name != "home" || projects[0].Count != 1 {
		t.Errorf("Projects() = %+v err=%v", projects, err)
	}
	contexts, err := svc.Contexts(ctx)
	if err != nil || len(contexts) != 1 || contexts[0].Name != "errands" || contexts[0].Count != 1 {
		t.Errorf("Contexts() = %+v err=%v", contexts, err)
	}
}

func TestLineNumbersSkipBlankLinesAndMove(t *testing.T) {
	svc, v, noteSvc := newTodoFixture(t)
	ctx := context.Background()

	content := "---\nid: " + testTodoID + "\n---\nFirst task\n\nSecond task +home\n"
	if err := v.WriteAtomic("todo.md", []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := noteSvc.ReindexFile(ctx, "todo.md"); err != nil {
		t.Fatal(err)
	}
	list, err := svc.List(ctx, ListFilter{Status: "all"})
	if err != nil || list.Total != 2 {
		t.Fatalf("List = %+v err=%v", list, err)
	}
	if list.Todos[0].Line != 4 || list.Todos[1].Line != 6 {
		t.Fatalf("line numbers = %d, %d; want 4, 6", list.Todos[0].Line, list.Todos[1].Line)
	}

	etag := notes.ETag([]byte(content))
	moved, err := svc.Move(ctx, MoveInput{
		File: "todo.md", Line: list.Todos[1].Line, LineHash: list.Todos[1].LineHash, ToFile: "todos/garden.md",
	}, etag)
	if err != nil {
		t.Fatalf("Move() error = %v", err)
	}
	if !moved.Moved || moved.To != "todos/garden.md" || moved.Todo.Raw != "Second task +home" || moved.Todo.Line != 4 {
		t.Fatalf("Move result = %+v", moved)
	}
	source, _, _ := v.Read("todo.md")
	if string(source) != "---\nid: "+testTodoID+"\n---\nFirst task\n\n" {
		t.Errorf("source after move = %q", source)
	}
	// Moving to an existing destination requires to_etag.
	if _, err := svc.Move(ctx, MoveInput{
		File: "todo.md", Line: 4, ToFile: "todos/garden.md",
	}, notes.ETag(source)); !errors.Is(err, notes.ErrPreconditionRequired) {
		t.Errorf("Move to existing without to_etag err = %v, want ErrPreconditionRequired", err)
	}

}
