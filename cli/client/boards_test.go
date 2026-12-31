package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWhiteboardClientUsesIfMatchAndRawScene(t *testing.T) {
	var gotMethod, gotPath, gotIfMatch, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		gotIfMatch = r.Header.Get("If-Match")
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		if r.Method == http.MethodGet {
			w.Header().Set("ETag", `"scene-1"`)
			_, _ = w.Write([]byte(`{"type":"excalidraw","elements":[]}`))
			return
		}
		if r.Header.Get("If-Match") == `"scene-1"` {
			w.Header().Set("ETag", `"scene-2"`)
			_, _ = w.Write([]byte(gotBody))
			return
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusPreconditionFailed)
		_ = json.NewEncoder(w).Encode(map[string]any{"type": "etag_mismatch", "title": "Precondition Failed", "status": 412, "detail": "stale"})
	}))
	defer srv.Close()

	c := New(srv.URL)
	c.Token = "token"
	board, err := c.GetWhiteboard(context.Background(), "whiteboards/Kitchen Plans.excalidraw")
	if err != nil {
		t.Fatalf("GetWhiteboard() error = %v", err)
	}
	if board.Path != "whiteboards/Kitchen Plans.excalidraw" || board.ETag != `"scene-1"` {
		t.Fatalf("board = %+v", board)
	}
	if gotMethod != http.MethodGet || !strings.Contains(gotPath, "Kitchen") {
		t.Fatalf("GET request = %s %s", gotMethod, gotPath)
	}
	if gotPath != "/api/v1/whiteboards/whiteboards/Kitchen Plans.excalidraw" {
		t.Fatalf("GET path = %q", gotPath)
	}

	scene := []byte(`{"type":"excalidraw","elements":[{"id":"a"}]}`)
	updated, err := c.UpdateWhiteboard(context.Background(), "whiteboards/Kitchen Plans.excalidraw", scene, board.ETag)
	if err != nil {
		t.Fatalf("UpdateWhiteboard() error = %v", err)
	}
	if gotMethod != http.MethodPut || gotIfMatch != `"scene-1"` || gotBody != string(scene) {
		t.Fatalf("PUT request = %s path=%q if-match=%q body=%s", gotMethod, gotPath, gotIfMatch, gotBody)
	}
	if updated.ETag != `"scene-2"` || string(updated.Scene) != string(scene) {
		t.Fatalf("updated = %+v", updated)
	}

	if _, err := c.UpdateWhiteboard(context.Background(), "whiteboards/Kitchen Plans.excalidraw", scene, `"stale"`); err == nil {
		t.Fatal("stale UpdateWhiteboard() error = nil, want conflict")
	}
}

func TestDeleteWhiteboardClientUsesIfMatch(t *testing.T) {
	var gotMethod, gotPath, gotIfMatch string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotIfMatch = r.Method, r.URL.Path, r.Header.Get("If-Match")
		if gotIfMatch != `"scene-1"` {
			w.Header().Set("Content-Type", "application/problem+json")
			w.WriteHeader(http.StatusPreconditionFailed)
			_ = json.NewEncoder(w).Encode(map[string]any{"type": "etag_mismatch", "title": "Precondition Failed", "status": 412, "detail": "stale"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(BoardDeleteResult{Deleted: true, TrashPath: ".lewnotes/trash/whiteboards/Kitchen Plans.excalidraw"})
	}))
	defer srv.Close()

	c := New(srv.URL)
	c.Token = "token"
	result, err := c.DeleteWhiteboard(context.Background(), "whiteboards/Kitchen Plans.excalidraw", `"scene-1"`)
	if err != nil {
		t.Fatalf("DeleteWhiteboard() error = %v", err)
	}
	if gotMethod != http.MethodDelete || gotPath != "/api/v1/whiteboards/whiteboards/Kitchen Plans.excalidraw" || gotIfMatch != `"scene-1"` {
		t.Fatalf("DELETE request = %s path=%q if-match=%q", gotMethod, gotPath, gotIfMatch)
	}
	if !result.Deleted || !strings.HasPrefix(result.TrashPath, ".lewnotes/trash/") {
		t.Fatalf("delete result = %+v", result)
	}
	if _, err := c.DeleteWhiteboard(context.Background(), "whiteboards/Kitchen Plans.excalidraw", `"stale"`); err == nil {
		t.Fatal("stale DeleteWhiteboard() error = nil, want conflict")
	}
}

func TestMoveWhiteboardClientPostsRename(t *testing.T) {
	var gotMethod, gotPath string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"moved": true,
			"whiteboard": map[string]any{
				"path": "whiteboards/Hall.excalidraw", "etag": `"scene-2"`,
				"size": 20, "element_count": 1, "has_files": false,
				"updated_at": "2026-12-28T10:00:00Z",
			},
			"links_rewritten": 2,
		})
	}))
	defer srv.Close()

	c := New(srv.URL)
	c.Token = "token"
	result, err := c.MoveWhiteboard(context.Background(), "whiteboards/Kitchen.excalidraw", "whiteboards/Hall", false)
	if err != nil {
		t.Fatalf("MoveWhiteboard() error = %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/v1/whiteboards/move" {
		t.Fatalf("move request = %s %s", gotMethod, gotPath)
	}
	if gotBody["path"] != "whiteboards/Kitchen.excalidraw" || gotBody["new_path"] != "whiteboards/Hall" || gotBody["rewrite_links"] != false {
		t.Fatalf("move body = %#v", gotBody)
	}
	if !result.Moved || result.Whiteboard.Path != "whiteboards/Hall.excalidraw" || result.LinksRewritten != 2 {
		t.Fatalf("move result = %+v", result)
	}
}
