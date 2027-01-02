package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/caleblewallen/lewnotes/cli/client"
	"github.com/caleblewallen/lewnotes/cli/internal/config"
)

const (
	kitchenID = "01ARZ3NDEKTSV4RRFFQ69G5FAV"
	gardenID  = "01ARZ3NDEKTSV4RRFFQ69G5FAW"
)

type fakeServer struct {
	t                        *testing.T
	server                   *httptest.Server
	token                    string
	mu                       sync.Mutex
	notes                    map[string]*client.Note
	boards                   map[string]*client.Board
	todos                    []client.TodoItem
	attachments              []client.AttachmentSummary
	conflictPatch            bool
	conflictBoardDelete      bool
	conflictAttachmentDelete bool
	lastAttachmentDeletePath string
	lastAttachmentDelete     string
	boardSceneGets           int
	etagCounter              int
	setupRequired            bool
	lastSetupDeviceName      string
	serverVersion            string
	metaFeatures             []string
	minCLIVersion            string
	breakingChanges          []string
}

func (f *fakeServer) compatibility() client.Compatibility {
	compat := client.Compatibility{APIVersion: 1, MinCLIVersion: f.minCLIVersion}
	if compat.MinCLIVersion == "" {
		compat.MinCLIVersion = "0.2.0"
	}
	compat.BreakingChanges = append([]string{}, f.breakingChanges...)
	return compat
}

func (f *fakeServer) version() string {
	if f.serverVersion == "" {
		return "test-1"
	}
	return f.serverVersion
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()
	f := &fakeServer{
		t:     t,
		notes: map[string]*client.Note{},
		metaFeatures: []string{
			"notes", "wikilinks", "search", "tree", "directories", "attachments",
			"whiteboards", "todos", "trash", "sse", "projects",
		},
	}
	f.notes["Kitchen.md"] = &client.Note{
		ID: kitchenID, Path: "Kitchen.md", Title: "Kitchen", ETag: `"etag-kitchen"`,
		Size: 24, UpdatedAt: "2026-11-20T12:00:00Z", Tags: []string{"home"},
		Frontmatter: map[string]any{"id": kitchenID},
		Content:     "# Kitchen\n\nSee [[Garden]]\n", Body: "See [[Garden]]\n",
		Links: []client.Link{{
			ID: gardenID, Path: "garden/Garden.md", Title: "Garden", Target: "Garden",
			Kind: "link", Resolution: "exact", Line: 3,
		}},
		Backlinks: []client.Backlink{},
	}
	f.notes["garden/Garden.md"] = &client.Note{
		ID: gardenID, Path: "garden/Garden.md", Title: "Garden", ETag: `"etag-garden"`,
		Size: 18, UpdatedAt: "2026-11-19T09:30:00Z", Tags: []string{},
		Frontmatter: map[string]any{"id": gardenID},
		Content:     "# Garden\n", Body: "Garden\n",
		Links: []client.Link{},
		Backlinks: []client.Backlink{{
			ID: kitchenID, Path: "Kitchen.md", Title: "Kitchen", Kind: "link", Line: 3,
		}},
	}
	f.todos = []client.TodoItem{{
		Path: "todo.md", Line: 4, LineHash: "b974a8a570a4dbc4d6f91eeba815125db3e7ce943c0b05b59c0ca83ecea9735d",
		Raw: "Call plumber +home @errands due:2026-01-12",
		Fields: client.TodoFields{
			Description: "Call plumber +home @errands due:2026-01-12",
			Projects:    []string{"home"}, Contexts: []string{"errands"},
			Due: "2026-01-12", Metadata: map[string]string{"due": "2026-01-12"},
		},
	}}
	f.attachments = []client.AttachmentSummary{{
		Path:   "attachments/notes/kitchen/Kitchen Sketch.png",
		SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Size:   24, MIME: "image/png", Orphaned: true,
	}}
	f.boards = map[string]*client.Board{
		"whiteboards/Kitchen.excalidraw": {
			Path: "whiteboards/Kitchen.excalidraw", ETag: `"etag-board-kitchen"`,
			Scene: json.RawMessage(`{"type":"excalidraw","version":2,"source":"lewnotes","elements":[{"id":"a","type":"rectangle"},{"id":"b","type":"text"}],"appState":{},"files":{}}`),
		},
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.server.Close)

	secret := make([]byte, client.TokenSecretBytes)
	if _, err := rand.Read(secret); err != nil {
		t.Fatal(err)
	}
	f.token = "lnt." + base64.RawURLEncoding.EncodeToString([]byte(f.server.URL)) + "." +
		kitchenID + "." + base64.RawURLEncoding.EncodeToString(secret)
	return f
}

func (f *fakeServer) url() string { return f.server.URL }

func (f *fakeServer) handle(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch {
	case path == "/api/v1/health":
		f.mu.Lock()
		health := map[string]any{
			"ok": true, "version": f.version(), "uptime_seconds": 1.5, "compatibility": f.compatibility(),
		}
		f.mu.Unlock()
		writeTestJSON(w, http.StatusOK, health)
		return
	case path == "/api/v1/auth/status":
		f.mu.Lock()
		setupRequired := f.setupRequired
		serverVersion := f.version()
		f.mu.Unlock()
		if setupRequired {
			writeTestJSON(w, http.StatusOK, map[string]any{"setup_required": true, "version": serverVersion})
			return
		}
		writeTestJSON(w, http.StatusOK, map[string]any{"setup_required": false, "instance_name": "home", "version": serverVersion})
		return
	case path == "/api/v1/auth/setup" && r.Method == http.MethodPost:
		var req struct {
			Password     string `json:"password"`
			InstanceName string `json:"instance_name"`
			DeviceName   string `json:"device_name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Password == "" {
			writeProblem(w, http.StatusBadRequest, "invalid_body", "bad body")
			return
		}
		f.mu.Lock()
		if !f.setupRequired {
			f.mu.Unlock()
			writeProblem(w, http.StatusConflict, "setup_complete", "already set up")
			return
		}
		f.setupRequired = false
		f.lastSetupDeviceName = req.DeviceName
		f.mu.Unlock()
		instance := req.InstanceName
		if instance == "" {
			instance = "lewnotes"
		}
		writeTestJSON(w, http.StatusCreated, map[string]any{
			"username": "owner", "auth": "session", "csrf_token": "csrf", "instance_name": instance,
			"device_token": map[string]any{
				"token": f.token, "id": kitchenID, "name": req.DeviceName, "prefix": "lnt.test…", "scope": "full",
				"created_at": "2026-12-31T00:00:00Z", "last_used_at": nil,
			},
		})
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+f.token {
		writeProblem(w, http.StatusUnauthorized, "unauthenticated", "Sign in or provide a valid device token.")
		return
	}

	switch {
	case path == "/api/v1/meta":
		f.mu.Lock()
		meta := map[string]any{
			"version":       f.version(),
			"instance_name": "home",
			"features":      append([]string{}, f.metaFeatures...),
			"limits":        map[string]any{},
			"compatibility": f.compatibility(),
		}
		f.mu.Unlock()
		writeTestJSON(w, http.StatusOK, meta)
	case path == "/api/v1/auth/me":
		writeTestJSON(w, http.StatusOK, map[string]any{
			"username": "caleb", "auth": "token", "instance_name": "home",
			"token": map[string]string{"id": kitchenID, "name": "cli", "scope": "full"},
		})
	case path == "/api/v1/notes" && r.Method == http.MethodGet:
		f.listNotes(w, r)
	case path == "/api/v1/notes" && r.Method == http.MethodPost:
		f.createNote(w, r)
	case path == "/api/v1/notes/by-path":
		f.getByPath(w, r)
	case strings.HasPrefix(path, "/api/v1/notes/"):
		f.noteAction(w, r)
	case path == "/api/v1/search":
		if strings.HasPrefix(r.URL.Query().Get("q"), "todo:") {
			writeTestJSON(w, http.StatusOK, map[string]any{
				"hits": []client.SearchHit{{
					Path: "todo.md", Title: "Call plumber +home @errands", Snippet: "Call <mark>plumber</mark> +home @errands",
					Tags: []string{}, Type: "todo", Line: 4, LineHash: "hash-4", Raw: "Call plumber +home @errands",
					Fields: &client.TodoFields{
						Description: "Call plumber +home @errands", Projects: []string{"home"}, Contexts: []string{"errands"}, Due: "2026-12-30",
					},
				}},
				"total": 1,
			})
			return
		}
		writeTestJSON(w, http.StatusOK, map[string]any{
			"hits": []client.SearchHit{
				{ID: kitchenID, Path: "Kitchen.md", Title: "Kitchen", Snippet: "See <mark>Garden</mark>", Tags: []string{"home"}, Type: "note"},
				{ID: gardenID, Path: "garden/Garden.md", Title: "Garden", Snippet: "A <mark>garden</mark>", Tags: []string{}, Type: "note"},
			},
			"total": 2,
		})
	case path == "/api/v1/todos" && r.Method == http.MethodGet:
		f.mu.Lock()
		items := append([]client.TodoItem{}, f.todos...)
		f.mu.Unlock()
		writeTestJSON(w, http.StatusOK, client.TodoList{Todos: items, Total: len(items)})
	case path == "/api/v1/todos/projects":
		writeTestJSON(w, http.StatusOK, map[string]any{"projects": []client.TodoCount{{Name: "home", Count: 1}}})
	case path == "/api/v1/todos/contexts":
		writeTestJSON(w, http.StatusOK, map[string]any{"contexts": []client.TodoCount{{Name: "errands", Count: 1}}})
	case path == "/api/v1/attachments" && r.Method == http.MethodGet:
		f.mu.Lock()
		items := append([]client.AttachmentSummary{}, f.attachments...)
		f.mu.Unlock()
		if r.URL.Query().Get("orphaned") == "true" {
			filtered := items[:0]
			for _, item := range items {
				if item.Orphaned {
					filtered = append(filtered, item)
				}
			}
			items = filtered
		}
		writeTestJSON(w, http.StatusOK, client.AttachmentList{Attachments: items, Total: len(items)})
	case strings.HasPrefix(path, "/api/v1/attachments/") && (r.Method == http.MethodGet || r.Method == http.MethodDelete):
		rel := strings.TrimPrefix(path, "/api/v1/attachments/")
		f.mu.Lock()
		defer f.mu.Unlock()
		index := -1
		for i := range f.attachments {
			if f.attachments[i].Path == rel {
				index = i
				break
			}
		}
		if index < 0 {
			writeProblem(w, http.StatusNotFound, "attachment_not_found", "No attachment exists at that path.")
			return
		}
		currentETag := attachmentETag(rel)
		if r.Method == http.MethodGet {
			w.Header().Set("ETag", currentETag)
			writeTestJSON(w, http.StatusOK, client.AttachmentInfo{Path: rel, ETag: currentETag})
			return
		}
		ifMatch := r.Header.Get("If-Match")
		f.lastAttachmentDeletePath = rel
		f.lastAttachmentDelete = ifMatch
		if strings.TrimSpace(ifMatch) == "" {
			writeProblem(w, http.StatusPreconditionRequired, "if_match_required", "Send If-Match with the attachment's current ETag.")
			return
		}
		if f.conflictAttachmentDelete || ifMatch != currentETag {
			w.Header().Set("ETag", currentETag)
			writeProblem(w, http.StatusPreconditionFailed, "etag_mismatch", "The attachment changed since your ETag. Refetch it and retry.")
			return
		}
		f.attachments = append(f.attachments[:index], f.attachments[index+1:]...)
		writeTestJSON(w, http.StatusOK, client.AttachmentDeleteResult{
			Deleted: true, Path: rel, TrashPath: ".lewnotes/trash/" + rel,
		})
	case path == "/api/v1/whiteboards" && r.Method == http.MethodGet:
		f.mu.Lock()
		names := make([]string, 0, len(f.boards))
		for name := range f.boards {
			names = append(names, name)
		}
		sort.Strings(names)
		summaries := make([]client.BoardSummary, 0, len(names))
		for _, name := range names {
			board := f.boards[name]
			summaries = append(summaries, boardSummary(*board))
		}
		f.mu.Unlock()
		writeTestJSON(w, http.StatusOK, client.BoardList{Whiteboards: summaries, Total: len(summaries)})
	case path == "/api/v1/whiteboards" && r.Method == http.MethodPost:
		var req struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid_body", "bad body")
			return
		}
		boardPath := req.Path
		if !strings.HasSuffix(strings.ToLower(boardPath), ".excalidraw") {
			boardPath += ".excalidraw"
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		if _, exists := f.boards[boardPath]; exists {
			writeProblem(w, http.StatusConflict, "whiteboard_exists", "A whiteboard already exists at that path.")
			return
		}
		board := &client.Board{
			Path: boardPath, ETag: `"etag-board-new"`,
			Scene: json.RawMessage(`{"type":"excalidraw","version":2,"source":"lewnotes","elements":[],"appState":{},"files":{}}`),
		}
		f.boards[boardPath] = board
		writeTestJSON(w, http.StatusCreated, boardSummary(*board))
	case path == "/api/v1/whiteboards/move" && r.Method == http.MethodPost:
		var req struct {
			Path         string `json:"path"`
			NewPath      string `json:"new_path"`
			RewriteLinks *bool  `json:"rewrite_links"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Path) == "" || strings.TrimSpace(req.NewPath) == "" {
			writeProblem(w, http.StatusBadRequest, "invalid_body", "bad body")
			return
		}
		newPath := strings.TrimPrefix(strings.TrimSpace(req.NewPath), "/")
		if !strings.HasSuffix(strings.ToLower(newPath), ".excalidraw") {
			newPath += ".excalidraw"
		}
		rewrite := true
		if req.RewriteLinks != nil {
			rewrite = *req.RewriteLinks
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		board, ok := f.boards[req.Path]
		if !ok {
			writeProblem(w, http.StatusNotFound, "whiteboard_not_found", "No whiteboard exists at that path.")
			return
		}
		moved := newPath != req.Path
		if moved {
			if _, exists := f.boards[newPath]; exists {
				writeProblem(w, http.StatusConflict, "whiteboard_exists", "A whiteboard already exists at that path.")
				return
			}
			delete(f.boards, req.Path)
			renamed := *board
			renamed.Path = newPath
			f.boards[newPath] = &renamed
			board = &renamed
		}
		linksRewritten := 0
		if rewrite {
			linksRewritten = 1
		}
		writeTestJSON(w, http.StatusOK, client.BoardMoveResult{
			Moved: true, Whiteboard: boardSummary(*board), LinksRewritten: linksRewritten,
		})
	case strings.HasPrefix(path, "/api/v1/whiteboards/") && r.Method == http.MethodGet:
		boardPath := strings.TrimPrefix(path, "/api/v1/whiteboards/")
		f.mu.Lock()
		f.boardSceneGets++
		board, ok := f.boards[boardPath]
		f.mu.Unlock()
		if !ok {
			writeProblem(w, http.StatusNotFound, "whiteboard_not_found", "No whiteboard exists at that path.")
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("ETag", board.ETag)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(board.Scene)
	case strings.HasPrefix(path, "/api/v1/whiteboards/") && r.Method == http.MethodPut:
		boardPath := strings.TrimPrefix(path, "/api/v1/whiteboards/")
		ifMatch := r.Header.Get("If-Match")
		if strings.TrimSpace(ifMatch) == "" {
			writeProblem(w, http.StatusPreconditionRequired, "if_match_required", "Send If-Match with the whiteboard's current ETag.")
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeProblem(w, http.StatusBadRequest, "invalid_body", "Could not read the whiteboard scene.")
			return
		}
		var scene struct {
			Type     string            `json:"type"`
			Elements []json.RawMessage `json:"elements"`
		}
		if err := json.Unmarshal(body, &scene); err != nil || scene.Type != "excalidraw" || scene.Elements == nil {
			writeProblem(w, http.StatusBadRequest, "invalid_whiteboard", "Invalid whiteboard scene.")
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		board, ok := f.boards[boardPath]
		if !ok {
			writeProblem(w, http.StatusNotFound, "whiteboard_not_found", "No whiteboard exists at that path.")
			return
		}
		if ifMatch != "*" && ifMatch != board.ETag {
			w.Header().Set("ETag", board.ETag)
			writeProblem(w, http.StatusPreconditionFailed, "etag_mismatch", "The whiteboard changed since your ETag. Refetch it and retry.")
			return
		}
		updated := &client.Board{Path: boardPath, ETag: contentETag(body), Scene: json.RawMessage(body)}
		f.boards[boardPath] = updated
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("ETag", updated.ETag)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	case strings.HasPrefix(path, "/api/v1/whiteboards/") && r.Method == http.MethodDelete:
		boardPath := strings.TrimPrefix(path, "/api/v1/whiteboards/")
		ifMatch := r.Header.Get("If-Match")
		if strings.TrimSpace(ifMatch) == "" {
			writeProblem(w, http.StatusPreconditionRequired, "if_match_required", "Send If-Match with the whiteboard's current ETag.")
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		board, ok := f.boards[boardPath]
		if !ok {
			writeProblem(w, http.StatusNotFound, "whiteboard_not_found", "No whiteboard exists at that path.")
			return
		}
		if f.conflictBoardDelete || (ifMatch != "*" && ifMatch != board.ETag) {
			w.Header().Set("ETag", board.ETag)
			writeProblem(w, http.StatusPreconditionFailed, "etag_mismatch", "The whiteboard changed since your ETag. Refetch it and retry.")
			return
		}
		delete(f.boards, boardPath)
		writeTestJSON(w, http.StatusOK, client.BoardDeleteResult{Deleted: true, TrashPath: ".lewnotes/trash/" + boardPath})
	case path == "/api/v1/index/status":
		writeTestJSON(w, http.StatusOK, client.IndexStatus{
			State: "idle", Mode: "incremental", FilesTotal: 3, FilesDone: 3,
			StartedAt: "2026-11-20T12:00:00Z", FinishedAt: "2026-11-20T12:00:01Z",
			Warnings: []string{}, Notes: 2,
		})
	case path == "/api/v1/index/rescan":
		writeTestJSON(w, http.StatusAccepted, map[string]any{"state": "scanning", "full": true})
	case path == "/api/v1/tokens" && r.Method == http.MethodGet:
		writeTestJSON(w, http.StatusOK, map[string]any{"tokens": []any{
			map[string]any{
				"id": kitchenID, "name": "cli", "prefix": "lnt.test…", "scope": "full",
				"created_at": "2026-12-31T00:00:00Z", "last_used_at": nil,
			},
		}})
	case path == "/api/v1/tokens" && r.Method == http.MethodPost:
		var req struct {
			Name string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.Name) == "" {
			writeProblem(w, http.StatusBadRequest, "invalid_token_name", "name required")
			return
		}
		writeTestJSON(w, http.StatusCreated, map[string]any{
			"token": f.token, "id": gardenID, "name": req.Name, "prefix": "lnt.test…", "scope": "full",
			"created_at": "2026-12-31T00:00:00Z", "last_used_at": nil,
		})
	case strings.HasPrefix(path, "/api/v1/tokens/") && r.Method == http.MethodDelete:
		w.WriteHeader(http.StatusNoContent)
	default:
		writeProblem(w, http.StatusNotFound, "not_found", "No route matches this path.")
	}
}

func contentETag(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

func attachmentETag(rel string) string {
	return contentETag([]byte("attachment:" + rel))
}

func boardSummary(board client.Board) client.BoardSummary {
	var scene struct {
		Elements []json.RawMessage `json:"elements"`
		Files    map[string]any    `json:"files"`
	}
	_ = json.Unmarshal(board.Scene, &scene)
	return client.BoardSummary{
		Path: board.Path, ETag: board.ETag, Size: int64(len(board.Scene)),
		ElementCount: len(scene.Elements), HasFiles: len(scene.Files) > 0,
		UpdatedAt: "2026-11-22T10:00:00Z",
	}
}

func (f *fakeServer) listNotes(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	prefix := r.URL.Query().Get("path_prefix")
	paths := make([]string, 0, len(f.notes))
	for path := range f.notes {
		if prefix == "" || strings.HasPrefix(path, prefix) {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, _ = strconv.Atoi(raw)
	}
	summaries := make([]client.NoteSummary, 0, len(paths))
	for _, path := range paths {
		note := f.notes[path]
		summaries = append(summaries, client.NoteSummary{
			ID: note.ID, Path: note.Path, Title: note.Title, Excerpt: "Excerpt for " + note.Title,
			Tags: note.Tags, Size: note.Size, UpdatedAt: 1763200000,
		})
	}
	total := len(summaries)
	if limit >= 0 && total > limit {
		summaries = summaries[:limit]
	}
	writeTestJSON(w, http.StatusOK, client.NoteList{Notes: summaries, Total: total})
}

func (f *fakeServer) createNote(w http.ResponseWriter, r *http.Request) {
	var input client.CreateNoteInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeProblem(w, http.StatusBadRequest, "invalid_body", "bad body")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.notes[input.Path]; exists {
		writeProblem(w, http.StatusConflict, "note_exists", "A file already exists at that path.")
		return
	}
	id := fmt.Sprintf("01ARZ3NDEKTSV4RRFFQ69G5F%02d", len(f.notes))
	frontmatter := map[string]any{"id": id}
	for key, value := range input.Frontmatter {
		frontmatter[key] = value
	}
	note := &client.Note{
		ID: id, Path: input.Path, Title: strings.TrimSuffix(filepath.Base(input.Path), ".md"),
		ETag: `"etag-new"`, Size: int64(len(input.Content)), UpdatedAt: "2026-11-21T12:00:00Z",
		Tags: []string{}, Frontmatter: frontmatter, Content: input.Content, Body: input.Content,
		Links: []client.Link{}, Backlinks: []client.Backlink{},
	}
	f.notes[input.Path] = note
	writeTestJSON(w, http.StatusCreated, note)
}

func (f *fakeServer) getByPath(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	note, ok := f.notes[r.URL.Query().Get("path")]
	if !ok {
		writeProblem(w, http.StatusNotFound, "note_not_found", "No note matches that path.")
		return
	}
	writeTestJSON(w, http.StatusOK, note)
}

func (f *fakeServer) noteAction(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/notes/")
	parts := strings.Split(rest, "/")
	id := parts[0]
	f.mu.Lock()
	defer f.mu.Unlock()
	var note *client.Note
	for _, candidate := range f.notes {
		if candidate.ID == id {
			note = candidate
			break
		}
	}
	if note == nil {
		writeProblem(w, http.StatusNotFound, "note_not_found", "No note matches that id.")
		return
	}

	if len(parts) == 2 {
		switch parts[1] {
		case "links":
			writeTestJSON(w, http.StatusOK, map[string]any{"links": note.Links})
			return
		case "backlinks":
			writeTestJSON(w, http.StatusOK, map[string]any{"backlinks": note.Backlinks})
			return
		case "move":
			var req struct {
				Path string `json:"path"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			delete(f.notes, note.Path)
			note.Path = req.Path
			f.notes[note.Path] = note
			writeTestJSON(w, http.StatusOK, client.MoveResult{Moved: true, Note: *note, LinksRewritten: 1})
			return
		}
	}

	switch r.Method {
	case http.MethodGet:
		writeTestJSON(w, http.StatusOK, note)
	case http.MethodPut, http.MethodPatch:
		if f.conflictPatch || r.Header.Get("If-Match") != note.ETag {
			writeProblem(w, http.StatusPreconditionFailed, "etag_mismatch", "The note changed since your ETag.")
			return
		}
		if r.Method == http.MethodPut {
			var req struct {
				Content string `json:"content"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			note.Content = req.Content
			note.Body = req.Content
		} else {
			var req struct {
				Ops []client.PatchOp `json:"ops"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			for _, op := range req.Ops {
				switch op.Type {
				case "append":
					note.Content += op.Text
					note.Body += op.Text
				case "set_frontmatter":
					if note.Frontmatter == nil {
						note.Frontmatter = map[string]any{}
					}
					for key, value := range op.Frontmatter {
						if value == nil {
							delete(note.Frontmatter, key)
							continue
						}
						note.Frontmatter[key] = value
					}
				}
			}
		}
		f.etagCounter++
		note.ETag = fmt.Sprintf(`"etag-%d"`, f.etagCounter)
		note.Size = int64(len(note.Content))
		writeTestJSON(w, http.StatusOK, note)
	case http.MethodDelete:
		if r.Header.Get("If-Match") != note.ETag {
			writeProblem(w, http.StatusPreconditionFailed, "etag_mismatch", "The note changed since your ETag.")
			return
		}
		delete(f.notes, note.Path)
		writeTestJSON(w, http.StatusOK, client.DeleteResult{Deleted: true, TrashPath: ".lewnotes/trash/" + note.Path})
	default:
		writeProblem(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed.")
	}
}

func writeTestJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeProblem(w http.ResponseWriter, status int, kind, detail string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": kind, "title": http.StatusText(status), "status": status, "detail": detail,
	})
}

func runCLI(t *testing.T, args ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func withStdin(t *testing.T, content string) {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "stdin")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(content); err != nil {
		t.Fatal(err)
	}
	if _, err := file.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	previous := os.Stdin
	os.Stdin = file
	t.Cleanup(func() {
		os.Stdin = previous
		file.Close()
	})
}

func writeConfig(t *testing.T, f *fakeServer) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := config.Save(path, config.File{Server: f.url(), Token: f.token, DeviceName: "test-box"}); err != nil {
		t.Fatal(err)
	}
	return path
}

var updateGoldens = flag.Bool("update", false, "rewrite golden files")

func TestGoldenJSON(t *testing.T) {
	f := newFakeServer(t)
	cfgPath := writeConfig(t, f)
	previousVersion := version
	version = "test"
	t.Cleanup(func() { version = previousVersion })

	cases := []struct {
		name string
		args []string
	}{
		{"help", []string{"help", "--json"}},
		{"version", []string{"version", "--json"}},
		{"whoami", []string{"whoami", "--json", "--config", cfgPath}},
		{"config-get", []string{"config", "get", "--json", "--config", cfgPath}},
		{"note-list", []string{"note", "list", "--json", "--config", cfgPath}},
		{"note-show", []string{"note", "show", "Kitchen", "--json", "--config", cfgPath}},
		{"note-links", []string{"note", "links", "Kitchen", "--json", "--config", cfgPath}},
		{"note-backlinks", []string{"note", "backlinks", "Garden", "--json", "--config", cfgPath}},
		{"search", []string{"search", "garden", "--json", "--config", cfgPath}},
		{"index-status", []string{"index", "status", "--json", "--config", cfgPath}},
		{"skills-print", []string{"skills", "print", "--json"}},
		{"completion-bash", []string{"completion", "bash", "--json"}},
		{"todo-list", []string{"todo", "list", "--json", "--config", cfgPath}},
		{"todo-projects", []string{"todo", "projects", "--json", "--config", cfgPath}},
		{"todo-contexts", []string{"todo", "contexts", "--json", "--config", cfgPath}},
		{"attach-list", []string{"attach", "list", "--json", "--config", cfgPath}},
		{"board-list", []string{"board", "list", "--json", "--config", cfgPath}},
		{"board-show", []string{"board", "show", "Kitchen", "--json", "--config", cfgPath}},
		{"board-info", []string{"board", "info", "Kitchen", "--json", "--config", cfgPath}},
		{"board-info-path", []string{"board", "info", "whiteboards/Kitchen.excalidraw", "--json", "--config", cfgPath}},
		{"board-mv", []string{"board", "mv", "Kitchen", "whiteboards/Hall", "--json", "--config", cfgPath}},
		{"board-replace", []string{"board", "replace", "Hall", "--file", "testdata/board-replace.excalidraw", "--etag", `"etag-board-kitchen"`, "--json", "--config", cfgPath}},
		{"board-info-hall", []string{"board", "info", "Hall", "--json", "--config", cfgPath}},
		{"board-rm", []string{"board", "rm", "Hall", "--yes", "--json", "--config", cfgPath}},
	}

	errorCases := []struct {
		name     string
		args     []string
		wantCode int
		setup    func(*fakeServer)
	}{
		{"board-info-missing", []string{"board", "info", "Missing", "--json", "--config", cfgPath}, 1, nil},
		{"board-info-no-ref", []string{"board", "info", "--json", "--config", cfgPath}, 2, nil},
		{"board-info-blank", []string{"board", "info", "   ", "--json", "--config", cfgPath}, 2, nil},
		{"board-info-extra-arg", []string{"board", "info", "Kitchen", "extra", "--json", "--config", cfgPath}, 2, nil},
		{"board-info-ambiguous", []string{"board", "info", "Dup", "--json", "--config", cfgPath}, 3, func(f *fakeServer) {
			f.mu.Lock()
			defer f.mu.Unlock()
			for _, boardPath := range []string{"other/Dup.excalidraw", "second/Dup.excalidraw"} {
				f.boards[boardPath] = &client.Board{
					Path: boardPath, ETag: `"etag-` + boardPath + `"`,
					Scene: json.RawMessage(`{"type":"excalidraw","version":2,"elements":[],"appState":{},"files":{}}`),
				}
			}
		}},
	}

	if *updateGoldens {
		if err := os.MkdirAll("testdata/golden", 0o755); err != nil {
			t.Fatal(err)
		}
	}
	checkGolden := func(t *testing.T, name string, args []string, wantCode int) {
		t.Helper()
		stdout, stderr, code := runCLI(t, args...)
		if code != wantCode {
			t.Fatalf("exit = %d, want %d, stderr = %s, stdout = %s", code, wantCode, stderr, stdout)
		}
		got := normalizeGolden(stdout, cfgPath, f.url())
		path := filepath.Join("testdata", "golden", name+".json")
		if *updateGoldens {
			if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
			return
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("golden mismatch for %s\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkGolden(t, tc.name, tc.args, 0)
		})
	}
	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.setup != nil {
				tc.setup(f)
			}
			checkGolden(t, tc.name, tc.args, tc.wantCode)
		})
	}
}

func normalizeGolden(out, cfgPath, serverURL string) string {
	out = strings.ReplaceAll(out, cfgPath, "<CONFIG_PATH>")
	out = strings.ReplaceAll(out, serverURL, "<SERVER>")
	out = strings.ReplaceAll(out, runtime.GOOS, "<OS>")
	out = strings.ReplaceAll(out, runtime.GOARCH, "<ARCH>")
	return out
}

func TestHelpFlagWithJSONEmitsCatalogue(t *testing.T) {
	stdout, stderr, code := runCLI(t, "--help", "--json")
	if code != 0 {
		t.Fatalf("--help --json exit = %d, stderr = %s", code, stderr)
	}
	var envelope struct {
		OK   bool `json:"ok"`
		Data struct {
			Schema   string            `json:"schema"`
			Commands []json.RawMessage `json:"commands"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("--help --json is not valid JSON: %v\n%s", err, stdout)
	}
	if !envelope.OK || envelope.Data.Schema != "lewnotes.cli.v1" || len(envelope.Data.Commands) == 0 {
		t.Fatalf("--help --json did not emit the catalogue: %s", stdout)
	}

	want, _, wantCode := runCLI(t, "help", "--json")
	if wantCode != 0 || stdout != want {
		t.Errorf("--help --json differs from help --json\n--- got ---\n%s\n--- want ---\n%s", stdout, want)
	}

	sub, stderr, code := runCLI(t, "note", "new", "--help", "--json")
	if code != 0 {
		t.Fatalf("note new --help --json exit = %d, stderr = %s", code, stderr)
	}
	var command struct {
		Data struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(sub), &command); err != nil || command.Data.Name != "new" {
		t.Fatalf("note new --help --json = %s (err %v)", sub, err)
	}
}

func TestNonInteractiveLoginStoresCredential(t *testing.T) {
	f := newFakeServer(t)
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "nested", "config.toml")
	withStdin(t, f.token+"\n")

	stdout, stderr, code := runCLI(t, "login", "--server", f.url(), "--token-stdin", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("login exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	cfg, _, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server != f.url() || cfg.Token != f.token {
		t.Fatalf("stored config = %+v", cfg)
	}
	info, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("config mode = %o, want 600", info.Mode().Perm())
	}

	stdout, stderr, code = runCLI(t, "whoami", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("whoami exit = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, `"username": "caleb"`) {
		t.Errorf("whoami stdout = %s", stdout)
	}
}

func TestSetupStoresFirstDeviceToken(t *testing.T) {
	f := newFakeServer(t)
	f.setupRequired = true
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	withStdin(t, "correct horse battery staple\n")

	stdout, stderr, code := runCLI(t, "setup", f.url(), "--password-stdin", "--instance-name", "home",
		"--device-name", "headless-box", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("setup exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	if strings.Contains(stdout, f.token) {
		t.Fatalf("setup output leaked the device token: %s", stdout)
	}
	cfg, _, err := config.Load(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Server != f.url() || cfg.Token != f.token || cfg.DeviceName != "headless-box" {
		t.Fatalf("stored config = %+v", cfg)
	}
	f.mu.Lock()
	gotDevice := f.lastSetupDeviceName
	f.mu.Unlock()
	if gotDevice != "headless-box" {
		t.Errorf("setup device name = %q, want headless-box", gotDevice)
	}
	info, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("config mode = %o, want 600", info.Mode().Perm())
	}

	if _, _, code := runCLI(t, "whoami", "--json", "--config", cfgPath); code != 0 {
		t.Errorf("whoami after setup exit = %d", code)
	}

	withStdin(t, "correct horse battery staple\n")
	if _, _, code := runCLI(t, "setup", f.url(), "--password-stdin", "--json", "--config", cfgPath); code == 0 {
		t.Error("second setup should fail because the instance is already configured")
	}
}

func TestTokenCommands(t *testing.T) {
	f := newFakeServer(t)
	cfgPath := writeConfig(t, f)

	stdout, stderr, code := runCLI(t, "token", "list", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("token list exit = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, `"name": "cli"`) {
		t.Errorf("token list stdout = %s", stdout)
	}

	stdout, stderr, code = runCLI(t, "token", "create", "laptop", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("token create exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, `"name": "laptop"`) || !strings.Contains(stdout, f.token) {
		t.Errorf("token create stdout = %s", stdout)
	}

	stdout, stderr, code = runCLI(t, "token", "revoke", kitchenID, "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("token revoke exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	if !strings.Contains(stdout, `"revoked": true`) {
		t.Errorf("token revoke stdout = %s", stdout)
	}
}

func TestSearchTodoHits(t *testing.T) {
	f := newFakeServer(t)
	cfgPath := writeConfig(t, f)

	stdout, stderr, code := runCLI(t, "search", "todo:open plumber", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("search exit = %d, stderr = %s", code, stderr)
	}
	for _, want := range []string{`"type": "todo"`, `"line": 4`, `"line_hash": "hash-4"`, `"raw": "Call plumber +home @errands"`, `"projects": [`, `"home"`, `"contexts": [`, `"errands"`} {
		if !strings.Contains(stdout, want) {
			t.Errorf("todo search JSON missing %s:\n%s", want, stdout)
		}
	}

	stdout, stderr, code = runCLI(t, "search", "todo:open plumber", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("human search exit = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, "todo.md:4\tCall plumber +home @errands\tCall plumber +home @errands") {
		t.Errorf("todo human search output = %q", stdout)
	}
}

func TestAttachDeleteCLI(t *testing.T) {
	f := newFakeServer(t)
	cfgPath := writeConfig(t, f)

	const kitchenSketch = "attachments/notes/kitchen/Kitchen Sketch.png"
	const otherSketch = "attachments/other/Kitchen Sketch.png"

	if _, _, code := runCLI(t, "attach", "rm", "sketch.png", "--json", "--config", cfgPath); code != 2 {
		t.Fatalf("attach rm without --yes exit = %d, want 2", code)
	}
	if _, _, code := runCLI(t, "attach", "rm", "sketch.png", "extra", "--yes", "--json", "--config", cfgPath); code != 2 {
		t.Fatalf("attach rm extra arg exit = %d, want 2", code)
	}
	if _, _, code := runCLI(t, "attach", "rm", "--yes", "--json", "--config", cfgPath); code != 2 {
		t.Fatalf("attach rm missing path exit = %d, want 2", code)
	}

	f.mu.Lock()
	f.conflictAttachmentDelete = true
	f.mu.Unlock()
	if _, _, code := runCLI(t, "attach", "rm", kitchenSketch, "--yes", "--json", "--config", cfgPath); code != 5 {
		t.Fatalf("conflicting attach rm exit = %d, want 5", code)
	}
	f.mu.Lock()
	f.conflictAttachmentDelete = false
	f.attachments = append(f.attachments, client.AttachmentSummary{
		Path: otherSketch, SHA256: "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210",
		Size: 24, MIME: "image/png", Orphaned: true,
	})
	f.mu.Unlock()

	if _, _, code := runCLI(t, "attach", "rm", "Kitchen Sketch.png", "--yes", "--json", "--config", cfgPath); code != 3 {
		t.Fatalf("ambiguous attach rm exit = %d, want 3", code)
	}

	stdout, stderr, code := runCLI(t, "attach", "rm", "notes/kitchen/Kitchen Sketch.png", "--yes", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("attach rm exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	deleted := envelopeData[client.AttachmentDeleteResult](t, stdout)
	if !deleted.Deleted || deleted.Path != kitchenSketch || deleted.TrashPath != ".lewnotes/trash/"+kitchenSketch {
		t.Errorf("deleted = %+v", deleted)
	}
	f.mu.Lock()
	if f.lastAttachmentDeletePath != kitchenSketch || f.lastAttachmentDelete != attachmentETag(kitchenSketch) {
		t.Errorf("delete request path=%q if-match=%q", f.lastAttachmentDeletePath, f.lastAttachmentDelete)
	}
	remaining := len(f.attachments)
	f.mu.Unlock()
	if remaining != 1 {
		t.Fatalf("remaining attachments = %d, want 1", remaining)
	}

	stdout, stderr, code = runCLI(t, "attach", "rm", "Kitchen Sketch.png", "--yes", "--config", cfgPath)
	if code != 0 || stdout != "Moved "+otherSketch+" to .lewnotes/trash/"+otherSketch+"\n" {
		t.Fatalf("human attach rm = %d, stderr = %s, stdout = %q", code, stderr, stdout)
	}
	if _, _, code := runCLI(t, "attach", "rm", "Kitchen Sketch.png", "--yes", "--json", "--config", cfgPath); code != 1 {
		t.Fatalf("missing attach rm exit = %d, want 1", code)
	}
}

func TestAgentFlowAndConflict(t *testing.T) {
	f := newFakeServer(t)
	cfgPath := writeConfig(t, f)

	if _, stderr, code := runCLI(t, "search", "garden", "--json", "--config", cfgPath); code != 0 {
		t.Fatalf("search exit = %d, stderr = %s", code, stderr)
	}

	withStdin(t, "Follow up Friday\n")
	stdout, stderr, code := runCLI(t, "note", "append", "Kitchen", "--stdin", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("append exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	stdout, stderr, code = runCLI(t, "note", "show", "Kitchen", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("show exit = %d, stderr = %s", code, stderr)
	}
	if !strings.Contains(stdout, "Follow up Friday") {
		t.Errorf("show after append = %s", stdout)
	}

	f.mu.Lock()
	f.conflictPatch = true
	f.mu.Unlock()
	withStdin(t, "second write\n")
	_, _, code = runCLI(t, "note", "append", "Kitchen", "--stdin", "--json", "--config", cfgPath)
	if code != 5 {
		t.Errorf("conflicting append exit = %d, want 5", code)
	}
}

func TestNoteNewLivesInInbox(t *testing.T) {
	f := newFakeServer(t)
	cfgPath := writeConfig(t, f)

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"default", []string{"note", "new", "Hello", "--body", "hi", "--json"}, "inbox/Hello.md"},
		{"relative folder", []string{"note", "new", "Trip", "--folder", "projects", "--body", "hi", "--json"}, "inbox/projects/Trip.md"},
		{"explicit folder", []string{"note", "new", "Plan", "--folder", "inbox/plans", "--body", "hi", "--json"}, "inbox/plans/Plan.md"},
		{"slash is inbox", []string{"note", "new", "Slash", "--folder", "/", "--body", "hi", "--json"}, "inbox/Slash.md"},
		{"explicit path", []string{"note", "new", "Deep", "--path", "inbox/deep/Deep.md", "--body", "hi", "--json"}, "inbox/deep/Deep.md"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append(append([]string{}, tc.args...), "--config", cfgPath)
			stdout, stderr, code := runCLI(t, args...)
			if code != 0 {
				t.Fatalf("exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
			}
			f.mu.Lock()
			_, ok := f.notes[tc.want]
			f.mu.Unlock()
			if !ok {
				t.Fatalf("note was not created at %s", tc.want)
			}
		})
	}

	t.Run("path outside inbox", func(t *testing.T) {
		_, _, code := runCLI(t, "note", "new", "Root", "--path", "Root.md", "--json", "--config", cfgPath)
		if code != 2 {
			t.Fatalf("exit = %d, want 2", code)
		}
		f.mu.Lock()
		_, ok := f.notes["Root.md"]
		f.mu.Unlock()
		if ok {
			t.Fatal("a note outside the inbox was created")
		}
	})
}

func TestProjectHubCLIFlow(t *testing.T) {
	f := newFakeServer(t)
	cfgPath := writeConfig(t, f)

	stdout, stderr, code := runCLI(t, "project", "new", "Kitchen Renovation", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("project new exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	created := envelopeData[client.Note](t, stdout)
	if created.Path != "inbox/projects/Kitchen Renovation.md" {
		t.Errorf("created path = %q", created.Path)
	}
	if created.Frontmatter["project"] != "kitchen-renovation" {
		t.Errorf("project frontmatter = %v", created.Frontmatter["project"])
	}
	if !strings.Contains(created.Content, "## Brief") || !strings.Contains(created.Content, "+kitchen-renovation") {
		t.Errorf("hub template = %q", created.Content)
	}

	stdout, stderr, code = runCLI(t, "project", "new", "Garden", "--key", "+Garden", "--folder", "plans",
		"--body", "# Garden\n", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("project new custom exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	custom := envelopeData[client.Note](t, stdout)
	if custom.Path != "inbox/plans/Garden.md" || custom.Frontmatter["project"] != "garden" {
		t.Errorf("custom hub = %+v", custom)
	}
	if custom.Content != "# Garden\n" {
		t.Errorf("custom content = %q", custom.Content)
	}

	stdout, stderr, code = runCLI(t, "project", "mark", "Kitchen Renovation", "Kitchen", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("project mark exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	marked := envelopeData[client.Note](t, stdout)
	if marked.Frontmatter["project"] != "kitchen" {
		t.Errorf("marked frontmatter = %v", marked.Frontmatter)
	}

	stdout, stderr, code = runCLI(t, "project", "unmark", "Kitchen Renovation", "--json", "--config", cfgPath)
	if code != 0 {
		t.Fatalf("project unmark exit = %d, stderr = %s, stdout = %s", code, stderr, stdout)
	}
	unmarked := envelopeData[client.Note](t, stdout)
	if _, ok := unmarked.Frontmatter["project"]; ok {
		t.Errorf("unmark left project frontmatter = %v", unmarked.Frontmatter)
	}

	if _, _, code := runCLI(t, "project", "new", "Bad", "--key", "a b", "--json", "--config", cfgPath); code != 2 {
		t.Errorf("bad key exit = %d, want 2", code)
	}
	if _, _, code := runCLI(t, "project", "mark", "Kitchen Renovation", "--json", "--config", cfgPath); code != 2 {
		t.Errorf("missing mark key exit = %d, want 2", code)
	}
}

func TestAuthFailureExitCode(t *testing.T) {
	f := newFakeServer(t)
	_, _, code := runCLI(t, "whoami", "--json", "--server", f.url(), "--token", "lnt.invalid")
	if code != 4 {
		t.Errorf("whoami with bad token exit = %d, want 4", code)
	}
}

func TestAmbiguousRefExitsThree(t *testing.T) {
	f := newFakeServer(t)
	f.mu.Lock()
	f.notes["other/Kitchen.md"] = &client.Note{
		ID: "01ARZ3NDEKTSV4RRFFQ69G5FAX", Path: "other/Kitchen.md", Title: "Kitchen II",
		ETag: `"etag-other"`, Content: "# Kitchen II\n", Body: "Kitchen II\n",
		Tags: []string{}, Links: []client.Link{}, Backlinks: []client.Backlink{},
	}
	f.mu.Unlock()
	_, _, code := runCLI(t, "note", "show", "Kitchen", "--json",
		"--server", f.url(), "--token", f.token)
	if code != 3 {
		t.Errorf("ambiguous show exit = %d, want 3", code)
	}
}

func TestParseCommandFlagsAllowsFlagsAfterPositionals(t *testing.T) {
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	limit := fs.Int("limit", 0, "")
	yes := fs.Bool("yes", false, "")
	args, err := parseCommandFlags(fs, []string{"ref", "--limit", "7", "--yes"})
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 1 || args[0] != "ref" || *limit != 7 || !*yes {
		t.Fatalf("args = %v limit = %d yes = %v", args, *limit, *yes)
	}
}
