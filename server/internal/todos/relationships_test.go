package todos

import (
	"context"
	"testing"

	"github.com/caleblewallen/lewnotes/server/internal/notes"
)

func TestProjectAndDescriptionNoteResolution(t *testing.T) {
	svc, _, noteSvc := newTodoFixture(t)
	ctx := context.Background()

	projectNote, err := noteSvc.Create(ctx, notes.CreateInput{
		Path: "inbox/Kitchen.md", Content: "# Kitchen\n", Frontmatter: map[string]any{"project": "kitchen"},
	})
	if err != nil {
		t.Fatalf("create project note: %v", err)
	}
	description, err := noteSvc.Create(ctx, notes.CreateInput{
		Path: "inbox/Sink.md", Content: "# Sink details\n",
	})
	if err != nil {
		t.Fatalf("create description note: %v", err)
	}

	item, etag, err := svc.Add(ctx, AddInput{File: "todo.md", Text: "Fix sink +kitchen note:" + description.ID}, "")
	if err != nil {
		t.Fatalf("add todo: %v", err)
	}
	if item.Links == nil || len(item.Links.Projects) != 1 || item.Links.Note == nil {
		t.Fatalf("links = %+v", item.Links)
	}
	project := item.Links.Projects[0]
	if project.Key != "kitchen" || project.Resolution != "resolved" || project.ID != projectNote.ID || project.Path != projectNote.Path {
		t.Errorf("project link = %+v, want note %s at %s", project, projectNote.ID, projectNote.Path)
	}
	if item.Links.Note.Resolution != "resolved" || item.Links.Note.ID != description.ID || item.Links.Note.Path != description.Path {
		t.Errorf("note link = %+v", item.Links.Note)
	}

	// A note id survives moving the description note.
	if _, err := noteSvc.Move(ctx, description.ID, "inbox/Sink details.md", true); err != nil {
		t.Fatalf("move description note: %v", err)
	}
	listed, err := svc.List(ctx, ListFilter{})
	if err != nil || listed.Total != 1 {
		t.Fatalf("list = %+v, err %v", listed, err)
	}
	movedNote := listed.Todos[0].Links.Note
	if movedNote == nil || movedNote.Resolution != "resolved" || movedNote.ID != description.ID || movedNote.Path != "inbox/Sink details.md" {
		t.Errorf("moved note link = %+v", movedNote)
	}

	projects, err := svc.ProjectList(ctx)
	if err != nil || len(projects) != 1 {
		t.Fatalf("projects = %+v, err %v", projects, err)
	}
	if projects[0].Key != "kitchen" || projects[0].Path != projectNote.Path || projects[0].Open != 1 || projects[0].Done != 0 {
		t.Errorf("project summary = %+v", projects[0])
	}
	counts, err := svc.Projects(ctx)
	if err != nil || len(counts) != 1 || counts[0].Note == nil || counts[0].Note.Path != projectNote.Path {
		t.Errorf("project counts = %+v, err %v", counts, err)
	}

	// Clearing set.note removes the link but keeps the project relationship.
	empty := ""
	updated, _, err := svc.Patch(ctx, PatchInput{
		File: "todo.md", Line: item.Line, LineHash: item.LineHash,
		Set: Set{Note: &empty},
	}, etag)
	if err != nil {
		t.Fatalf("clear note: %v", err)
	}
	if updated.Links == nil || updated.Links.Note != nil || len(updated.Links.Projects) != 1 {
		t.Errorf("links after clear = %+v", updated.Links)
	}

	// A missing description note stays visible as unresolved.
	missing, nextETag, err := svc.Add(ctx, AddInput{File: "todo.md", Text: "Second +kitchen note:missing.md"}, updatedNoteETag(t, noteSvc))
	_ = nextETag
	if err != nil {
		t.Fatalf("add missing note todo: %v", err)
	}
	if missing.Links == nil || missing.Links.Note == nil || missing.Links.Note.Resolution != "unresolved" || missing.Links.Note.Ref != "missing.md" {
		t.Errorf("missing note link = %+v", missing.Links)
	}
}

func updatedNoteETag(t *testing.T, noteSvc *notes.Service) string {
	t.Helper()
	note, err := noteSvc.ReadByPath(context.Background(), "todo.md")
	if err != nil {
		t.Fatalf("read todo note: %v", err)
	}
	return note.ETag
}
