package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/caleblewallen/lewnotes/cli/client"
	"github.com/caleblewallen/lewnotes/cli/internal/config"
)

type cliAPIFake struct {
	t                *testing.T
	mu               sync.Mutex
	server           *httptest.Server
	etagCounter      int
	noteETag         string
	noteExists       bool
	todos            []client.TodoItem
	lastAdd          client.AddTodoInput
	lastAddIfMatch   string
	lastPatch        client.PatchTodoInput
	lastPatchIfMatch string
	lastListQuery    string
	lastUploadName   string
	lastUploadFolder string
	lastUploadBytes  []byte
	lastOrphaned     string
}

func newCLIFake(t *testing.T) (*cliAPIFake, string) {
	t.Helper()
	f := &cliAPIFake{t: t}
	f.server = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.server.Close)
	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Save(cfgPath, config.File{
		Server: f.server.URL, Token: "test-token", DeviceName: "test-box",
	}); err != nil {
		t.Fatal(err)
	}
	return f, cfgPath
}

func (f *cliAPIFake) nextETag() string {
	f.etagCounter++
	return fmt.Sprintf(`"etag-%d"`, f.etagCounter)
}

func (f *cliAPIFake) handle(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer test-token" {
		writeProblem(w, http.StatusUnauthorized, "unauthenticated", "Sign in or provide a valid device token.")
		return
	}
	f.mu.Lock()
	noteExists, noteETag := f.noteExists, f.noteETag
	f.mu.Unlock()

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/notes/by-path":
		if !noteExists {
			writeProblem(w, http.StatusNotFound, "note_not_found", "No note matches that id or path.")
			return
		}
		writeTestJSON(w, http.StatusOK, client.Note{
			ID: "01ARZ3NDEKTSV4RRFFQ69G5FAV", Path: r.URL.Query().Get("path"),
			ETag: noteETag, Tags: []string{}, Links: []client.Link{}, Backlinks: []client.Backlink{},
		})
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/todos":
		f.mu.Lock()
		f.lastListQuery = r.URL.RawQuery
		items := append([]client.TodoItem{}, f.todos...)
		f.mu.Unlock()
		writeTestJSON(w, http.StatusOK, client.TodoList{Todos: items, Total: len(items)})
	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/todos":
		var in client.AddTodoInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid_body", "bad body")
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.lastAdd = in
		f.lastAddIfMatch = r.Header.Get("If-Match")
		if f.noteExists {
			if f.lastAddIfMatch == "" {
				writeProblem(w, http.StatusPreconditionRequired, "if_match_required", "Send If-Match.")
				return
			}
			if f.lastAddIfMatch != f.noteETag {
				writeProblem(w, http.StatusPreconditionFailed, "etag_mismatch", "The todo file changed.")
				return
			}
		}
		etag := f.nextETag()
		f.noteExists = true
		f.noteETag = etag
		item := client.TodoItem{
			Path: in.File, Line: 4 + len(f.todos), LineHash: fmt.Sprintf("hash-%d", 4+len(f.todos)),
			Raw: in.Text, Fields: client.TodoFields{Description: in.Text, Projects: []string{}, Contexts: []string{}},
		}
		f.todos = append(f.todos, item)
		writeTestJSON(w, http.StatusCreated, client.TodoResult{Todo: item, ETag: etag})
	case r.Method == http.MethodPatch && r.URL.Path == "/api/v1/todos":
		var in client.PatchTodoInput
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid_body", "bad body")
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.lastPatch = in
		f.lastPatchIfMatch = r.Header.Get("If-Match")
		if !f.noteExists {
			writeProblem(w, http.StatusNotFound, "todo_file_not_found", "No todo file matches that path.")
			return
		}
		if f.lastPatchIfMatch == "" {
			writeProblem(w, http.StatusPreconditionRequired, "if_match_required", "Send If-Match.")
			return
		}
		if f.lastPatchIfMatch != f.noteETag {
			writeProblem(w, http.StatusPreconditionFailed, "etag_mismatch", "The todo file changed.")
			return
		}
		if in.LineHash == "stale" {
			writeProblem(w, http.StatusConflict, "todo_line_conflict", "todo line changed; current candidates: 4:hash-4")
			return
		}
		index := -1
		for i := range f.todos {
			if f.todos[i].Path == in.File && f.todos[i].Line == in.Line {
				index = i
				break
			}
		}
		if index < 0 {
			writeProblem(w, http.StatusNotFound, "todo_line_not_found", "No todo line exists at that line number.")
			return
		}
		item := f.todos[index]
		if in.Set != nil && in.Set.Completed != nil {
			item.Fields.Completed = *in.Set.Completed
			if *in.Set.Completed {
				item.Raw = "x 2026-12-23 " + item.Raw
			} else {
				item.Raw = strings.TrimPrefix(item.Raw, "x 2026-12-23 ")
			}
		}
		if in.Set != nil && in.Set.Due != nil {
			item.Raw += " due:" + *in.Set.Due
			item.Fields.Due = *in.Set.Due
		}
		for _, context := range in.AddContexts {
			item.Raw += " @" + strings.TrimPrefix(context, "@")
		}
		etag := f.nextETag()
		f.noteETag = etag
		item.LineHash = fmt.Sprintf("hash-updated-%d", f.etagCounter)
		f.todos[index] = item
		writeTestJSON(w, http.StatusOK, client.TodoResult{Todo: item, ETag: etag})
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/projects":
		writeTestJSON(w, http.StatusOK, map[string]any{"projects": []client.ProjectSummary{{
			Key: "home", ID: "01ARZ3NDEKTSV4RRFFQ69G5FAV", Path: "inbox/home.md", Title: "Home", Open: 2, Done: 1,
		}}})
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/todos/projects":
		writeTestJSON(w, http.StatusOK, map[string]any{"projects": []client.TodoCount{{
			Name: "home", Count: 1, Note: &client.NoteLink{Ref: "home", ID: "01ARZ3NDEKTSV4RRFFQ69G5FAV", Path: "inbox/home.md", Title: "Home", Resolution: "resolved"},
		}}})
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/todos/contexts":
		writeTestJSON(w, http.StatusOK, map[string]any{"contexts": []client.TodoCount{{Name: "errands", Count: 1}}})
	case r.Method == http.MethodPost && r.URL.Path == "/api/v1/attachments":
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid_multipart", "bad multipart")
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "missing_file", "missing file")
			return
		}
		defer file.Close()
		data, _ := io.ReadAll(file)
		folder := r.FormValue("folder")
		f.mu.Lock()
		f.lastUploadName = header.Filename
		f.lastUploadFolder = folder
		f.lastUploadBytes = data
		f.mu.Unlock()
		path := "attachments/"
		if folder != "" {
			path += folder + "/"
		}
		path += header.Filename
		writeTestJSON(w, http.StatusCreated, client.Attachment{
			Path: path, Markdown: "![[" + path + "]]", SHA256: "sha-test", Size: int64(len(data)), MIME: "image/png",
		})
	case r.Method == http.MethodGet && r.URL.Path == "/api/v1/attachments":
		f.mu.Lock()
		f.lastOrphaned = r.URL.Query().Get("orphaned")
		f.mu.Unlock()
		item := client.AttachmentSummary{
			Path: "attachments/notes/kitchen/sketch.png", SHA256: "sha-test",
			Size: 7, MIME: "image/png", Orphaned: true,
		}
		writeTestJSON(w, http.StatusOK, client.AttachmentList{
			Attachments: []client.AttachmentSummary{item}, Total: 1,
		})
	default:
		writeProblem(w, http.StatusNotFound, "not_found", "No route matches this path.")
	}
}

func envelopeData[T any](t *testing.T, stdout string) T {
	t.Helper()
	var envelope struct {
		OK   bool `json:"ok"`
		Data T    `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("decode envelope: %v\n%s", err, stdout)
	}
	if !envelope.OK {
		t.Fatalf("envelope not ok: %s", stdout)
	}
	return envelope.Data
}

func TestTodoCLIFlow(t *testing.T) {
	f, cfgPath := newCLIFake(t)

	stdout, stderr, code := runCLI(t, "todo", "add", "Call plumber +home @errands due:2026-01-12",
		"--file", "todo.md", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("todo add exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	added := envelopeData[client.TodoResult](t, stdout)
	if added.Todo.Path != "todo.md" || added.Todo.Line != 4 || added.Todo.Raw != "Call plumber +home @errands due:2026-01-12" {
		t.Errorf("added = %+v", added)
	}
	f.mu.Lock()
	if f.lastAdd.File != "todo.md" || f.lastAddIfMatch != "" {
		t.Errorf("first add request = %+v if-match=%q", f.lastAdd, f.lastAddIfMatch)
	}
	f.mu.Unlock()

	stdout, stderr, code = runCLI(t, "todo", "add", "Second task", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("second todo add exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	f.mu.Lock()
	if f.lastAddIfMatch == "" {
		t.Error("second todo add did not send If-Match")
	}
	f.mu.Unlock()

	stdout, stderr, code = runCLI(t, "todo", "add", "Linked task", "--note", "inbox/home.md", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("todo add --note exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	f.mu.Lock()
	if !strings.Contains(f.lastAdd.Text, "note:inbox/home.md") {
		t.Errorf("add with note text = %q", f.lastAdd.Text)
	}
	f.mu.Unlock()

	stdout, stderr, code = runCLI(t, "todo", "list", "--project", "home", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("todo list exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	items := envelopeData[[]client.TodoItem](t, stdout)
	if len(items) != 3 || items[0].Path != "todo.md" {
		t.Errorf("todo list data = %+v", items)
	}
	f.mu.Lock()
	if !strings.Contains(f.lastListQuery, "project=home") {
		t.Errorf("list query = %q, want project=home", f.lastListQuery)
	}
	f.mu.Unlock()

	// Completing sends completed=true plus the supplied line hash and ETag.
	stdout, stderr, code = runCLI(t, "todo", "done", "todo.md:4", "--line-hash", "hash-4",
		"--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("todo done exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	done := envelopeData[client.TodoResult](t, stdout)
	if !done.Todo.Fields.Completed || !strings.HasPrefix(done.Todo.Raw, "x ") {
		t.Errorf("done todo = %+v", done.Todo)
	}
	f.mu.Lock()
	if f.lastPatch.File != "todo.md" || f.lastPatch.Line != 4 || f.lastPatch.LineHash != "hash-4" ||
		f.lastPatch.Set == nil || f.lastPatch.Set.Completed == nil || !*f.lastPatch.Set.Completed ||
		f.lastPatchIfMatch == "" {
		t.Errorf("done patch = %+v if-match=%q", f.lastPatch, f.lastPatchIfMatch)
	}
	f.mu.Unlock()

	// A stale line hash is a conflict: exit 5 with the conflict error code.
	stdout, stderr, code = runCLI(t, "todo", "done", "todo.md:4", "--line-hash", "stale",
		"--json", "--config", cfgPath)
	if code != 5 {
		t.Fatalf("stale line hash exit = %d, want 5; stdout = %s stderr = %s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, `"code": "conflict"`) {
		t.Errorf("conflict stdout = %s", stdout)
	}

	stdout, stderr, code = runCLI(t, "todo", "undone", "todo.md:4", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("todo undone exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	f.mu.Lock()
	if f.lastPatch.Set == nil || f.lastPatch.Set.Completed == nil || *f.lastPatch.Set.Completed {
		t.Errorf("undone patch = %+v", f.lastPatch)
	}
	f.mu.Unlock()

	stdout, stderr, code = runCLI(t, "todo", "edit", "todo.md:4",
		"--set", "due=2026-02-01", "--add-context", "home", "--rm-project", "work",
		"--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("todo edit exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	edited := envelopeData[client.TodoResult](t, stdout)
	if !strings.Contains(edited.Todo.Raw, "due:2026-02-01") {
		t.Errorf("edited raw = %q", edited.Todo.Raw)
	}
	f.mu.Lock()
	if f.lastPatch.Set == nil || f.lastPatch.Set.Due == nil || *f.lastPatch.Set.Due != "2026-02-01" ||
		len(f.lastPatch.AddContexts) != 1 || f.lastPatch.AddContexts[0] != "home" ||
		len(f.lastPatch.RmProjects) != 1 || f.lastPatch.RmProjects[0] != "work" {
		t.Errorf("edit patch = %+v", f.lastPatch)
	}
	f.mu.Unlock()

	stdout, stderr, code = runCLI(t, "todo", "edit", "todo.md:4", "--note", "inbox/home.md",
		"--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("todo edit --note exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	f.mu.Lock()
	if f.lastPatch.Set == nil || f.lastPatch.Set.Note == nil || *f.lastPatch.Set.Note != "inbox/home.md" {
		t.Errorf("edit note patch = %+v", f.lastPatch)
	}
	f.mu.Unlock()
	if _, _, code := runCLI(t, "todo", "edit", "todo.md:4", "--note", "a b", "--json", "--config", cfgPath); code != 2 {
		t.Errorf("bad note ref exit = %d, want 2", code)
	}
	if _, _, code := runCLI(t, "todo", "edit", "todo.md:4", "--note", "x.md", "--clear-note", "--json", "--config", cfgPath); code != 2 {
		t.Errorf("note conflict flags exit = %d, want 2", code)
	}

	stdout, stderr, code = runCLI(t, "project", "list", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("project list exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	listed := envelopeData[[]client.ProjectSummary](t, stdout)
	if len(listed) != 1 || listed[0].Key != "home" || listed[0].Open != 2 || listed[0].Done != 1 {
		t.Errorf("projects = %+v", listed)
	}

	stdout, stderr, code = runCLI(t, "todo", "projects", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("todo projects exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	projects := envelopeData[[]client.TodoCount](t, stdout)
	if len(projects) != 1 || projects[0].Name != "home" || projects[0].Count != 1 {
		t.Errorf("projects = %+v", projects)
	}
	stdout, stderr, code = runCLI(t, "todo", "contexts", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("todo contexts exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	contexts := envelopeData[[]client.TodoCount](t, stdout)
	if len(contexts) != 1 || contexts[0].Name != "errands" {
		t.Errorf("contexts = %+v", contexts)
	}

	// Bad targets and empty edits are usage errors (exit 2).
	if _, _, code := runCLI(t, "todo", "done", "todo.md", "--json", "--config", cfgPath); code != 2 {
		t.Errorf("bad target exit = %d, want 2", code)
	}
	if _, _, code := runCLI(t, "todo", "edit", "todo.md:4", "--set", "bogus=1", "--json", "--config", cfgPath); code != 2 {
		t.Errorf("bad set key exit = %d, want 2", code)
	}
	if _, _, code := runCLI(t, "todo", "edit", "todo.md:4", "--json", "--config", cfgPath); code != 2 {
		t.Errorf("empty edit exit = %d, want 2", code)
	}
}

func TestAttachCLIFlow(t *testing.T) {
	f, cfgPath := newCLIFake(t)
	png := []byte("\x89PNG\r\n\x1a\nfake")
	dir := t.TempDir()
	local := filepath.Join(dir, "sketch.png")
	if err := os.WriteFile(local, png, 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, code := runCLI(t, "attach", local, "--folder", "notes/kitchen",
		"--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("attach exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	uploaded := envelopeData[client.Attachment](t, stdout)
	if uploaded.Path != "attachments/notes/kitchen/sketch.png" ||
		uploaded.Markdown != "![[attachments/notes/kitchen/sketch.png]]" {
		t.Errorf("uploaded = %+v", uploaded)
	}
	f.mu.Lock()
	if f.lastUploadName != "sketch.png" || f.lastUploadFolder != "notes/kitchen" ||
		string(f.lastUploadBytes) != string(png) {
		t.Errorf("upload request = name %q folder %q bytes %q",
			f.lastUploadName, f.lastUploadFolder, f.lastUploadBytes)
	}
	f.mu.Unlock()

	stdout, stderr, code = runCLI(t, "attach", "list", "--orphaned", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("attach list exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	listed := envelopeData[[]client.AttachmentSummary](t, stdout)
	if len(listed) != 1 || listed[0].Path != "attachments/notes/kitchen/sketch.png" || !listed[0].Orphaned {
		t.Errorf("attachments = %+v", listed)
	}
	f.mu.Lock()
	if f.lastOrphaned != "true" {
		t.Errorf("orphaned query = %q, want true", f.lastOrphaned)
	}
	f.mu.Unlock()

	// Human output shows the embed too.
	stdout, stderr, code = runCLI(t, "attach", local, "--folder", "notes/kitchen", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("human attach exit = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, "![[attachments/notes/kitchen/sketch.png]]") {
		t.Errorf("human attach output = %q", stdout)
	}
	if _, _, code := runCLI(t, "attach", dir, "--json", "--config", cfgPath); code != 2 {
		t.Errorf("attach directory exit = %d, want 2", code)
	}
}
