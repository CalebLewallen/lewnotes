package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/caleblewallen/lewnotes/server/internal/boards"
)

const apiBoardScene = `{"type":"excalidraw","version":2,"source":"api-test","elements":[{"id":"a","type":"rectangle"},{"id":"b","type":"text"}],"appState":{},"files":{"f1":{"id":"f1"}}}`

func TestWhiteboardsAPIFlow(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	if rec := client.do(http.MethodGet, "/api/v1/whiteboards", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"total":0`) {
		t.Fatalf("empty list = %d, %s", rec.Code, rec.Body.String())
	}

	created := client.do(http.MethodPost, "/api/v1/whiteboards", `{"path":"whiteboards/Kitchen"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d, %s", created.Code, created.Body.String())
	}
	var summary struct {
		Path         string `json:"path"`
		ETag         string `json:"etag"`
		ElementCount int    `json:"element_count"`
		HasFiles     bool   `json:"has_files"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &summary); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if summary.Path != "whiteboards/Kitchen.excalidraw" || summary.ETag == "" || summary.ElementCount != 0 || summary.HasFiles {
		t.Fatalf("created summary = %+v", summary)
	}
	if created.Header().Get("ETag") != summary.ETag {
		t.Fatalf("create ETag header = %q, want %q", created.Header().Get("ETag"), summary.ETag)
	}
	if loc := created.Header().Get("Location"); loc != "/api/v1/whiteboards/whiteboards/Kitchen.excalidraw" {
		t.Fatalf("Location = %q", loc)
	}

	if rec := client.do(http.MethodPost, "/api/v1/whiteboards", `{"path":"whiteboards/Kitchen"}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "whiteboard_exists") {
		t.Fatalf("duplicate create = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodPost, "/api/v1/whiteboards", `{"path":"../escape.excalidraw"}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "invalid_path") {
		t.Fatalf("traversal create = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodPost, "/api/v1/whiteboards", `{"path":""}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("empty create = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodGet, "/api/v1/whiteboards?bogus=1", ""); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "unknown_query_parameter") {
		t.Fatalf("unknown query = %d, %s", rec.Code, rec.Body.String())
	}

	boardURL := "/api/v1/whiteboards/whiteboards/Kitchen.excalidraw"
	fetched := client.do(http.MethodGet, boardURL, "")
	if fetched.Code != http.StatusOK {
		t.Fatalf("get = %d, %s", fetched.Code, fetched.Body.String())
	}
	if fetched.Header().Get("ETag") != summary.ETag {
		t.Fatalf("get ETag = %q, want %q", fetched.Header().Get("ETag"), summary.ETag)
	}
	var scene map[string]any
	if err := json.Unmarshal(fetched.Body.Bytes(), &scene); err != nil || scene["type"] != "excalidraw" {
		t.Fatalf("get body = %s, err = %v", fetched.Body.String(), err)
	}
	if rec := client.doRaw(http.MethodGet, boardURL, "", map[string]string{"If-None-Match": summary.ETag}); rec.Code != http.StatusNotModified {
		t.Fatalf("conditional get = %d, want 304", rec.Code)
	}

	if rec := client.do(http.MethodPut, boardURL, apiBoardScene); rec.Code != http.StatusPreconditionRequired {
		t.Fatalf("put without If-Match = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.doRaw(http.MethodPut, boardURL, `{"type":"excalidraw","elements":{}}`,
		map[string]string{"If-Match": summary.ETag}); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "invalid_whiteboard") {
		t.Fatalf("invalid put = %d, %s", rec.Code, rec.Body.String())
	}
	stale := `"` + strings.Repeat("0", 64) + `"`
	if rec := client.doRaw(http.MethodPut, boardURL, apiBoardScene, map[string]string{"If-Match": stale}); rec.Code != http.StatusPreconditionFailed ||
		!strings.Contains(rec.Body.String(), "etag_mismatch") || rec.Header().Get("ETag") != summary.ETag {
		t.Fatalf("stale put = %d, %s, etag=%q", rec.Code, rec.Body.String(), rec.Header().Get("ETag"))
	}

	put := client.doRaw(http.MethodPut, boardURL, apiBoardScene, map[string]string{"If-Match": summary.ETag})
	if put.Code != http.StatusOK {
		t.Fatalf("put = %d, %s", put.Code, put.Body.String())
	}
	updatedETag := put.Header().Get("ETag")
	if updatedETag == "" || updatedETag == summary.ETag {
		t.Fatalf("put ETag = %q, previous %q", updatedETag, summary.ETag)
	}
	if rec := client.do(http.MethodGet, boardURL, ""); rec.Code != http.StatusOK || rec.Header().Get("ETag") != updatedETag ||
		!strings.Contains(rec.Body.String(), `"api-test"`) {
		t.Fatalf("get after put = %d, %s", rec.Code, rec.Body.String())
	}

	list := client.do(http.MethodGet, "/api/v1/whiteboards", "")
	if list.Code != http.StatusOK {
		t.Fatalf("list = %d, %s", list.Code, list.Body.String())
	}
	var listed boards.ListResult
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if listed.Total != 1 || len(listed.Whiteboards) != 1 {
		t.Fatalf("listed = %+v", listed)
	}
	got := listed.Whiteboards[0]
	if got.Path != "whiteboards/Kitchen.excalidraw" || got.ETag != updatedETag || got.ElementCount != 2 || !got.HasFiles {
		t.Fatalf("listed board = %+v", got)
	}

	if rec := client.do(http.MethodGet, "/api/v1/whiteboards/whiteboards/Missing.excalidraw", ""); rec.Code != http.StatusNotFound ||
		!strings.Contains(rec.Body.String(), "whiteboard_not_found") {
		t.Fatalf("missing get = %d, %s", rec.Code, rec.Body.String())
	}

	// The list is served from the metadata table; a rescan rebuilds it from files.
	before := list.Body.String()
	if _, err := env.ix.DB().Exec(`DELETE FROM whiteboards`); err != nil {
		t.Fatal(err)
	}
	if rec := client.do(http.MethodGet, "/api/v1/whiteboards", ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"total":0`) {
		t.Fatalf("list after deleting metadata = %d, %s", rec.Code, rec.Body.String())
	}
	if _, err := env.scanner.Run(context.Background(), true); err != nil {
		t.Fatalf("scanner.Run() error = %v", err)
	}
	after := client.do(http.MethodGet, "/api/v1/whiteboards", "")
	if after.Code != http.StatusOK || after.Body.String() != before {
		t.Fatalf("rebuilt list = %d, %s; want %s", after.Code, after.Body.String(), before)
	}
}

func TestWhiteboardsMoveRewritesEmbeds(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	created := client.do(http.MethodPost, "/api/v1/whiteboards", `{"path":"whiteboards/Kitchen"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d, %s", created.Code, created.Body.String())
	}
	note := client.do(http.MethodPost, "/api/v1/notes",
		`{"path":"inbox/Note.md","content":`+mustJSON(t, `See ![[Kitchen.excalidraw]] and ![[whiteboards/Kitchen.excalidraw]].
`)+"}")
	if note.Code != http.StatusCreated {
		t.Fatalf("create note = %d, %s", note.Code, note.Body.String())
	}

	moved := client.do(http.MethodPost, "/api/v1/whiteboards/move",
		`{"path":"whiteboards/Kitchen.excalidraw","new_path":"inbox/Plan"}`)
	if moved.Code != http.StatusOK {
		t.Fatalf("move = %d, %s", moved.Code, moved.Body.String())
	}
	var result boards.MoveResult
	if err := json.Unmarshal(moved.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Moved || result.Whiteboard.Path != "inbox/Plan.excalidraw" || result.LinksRewritten != 1 {
		t.Fatalf("move result = %+v", result)
	}
	if rec := client.do(http.MethodGet, "/api/v1/whiteboards/whiteboards/Kitchen.excalidraw", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("old board get = %d, want 404", rec.Code)
	}
	if rec := client.do(http.MethodGet, "/api/v1/whiteboards/inbox/Plan.excalidraw", ""); rec.Code != http.StatusOK {
		t.Fatalf("new board get = %d, %s", rec.Code, rec.Body.String())
	}
	list := client.do(http.MethodGet, "/api/v1/whiteboards", "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"path":"inbox/Plan.excalidraw"`) ||
		strings.Contains(list.Body.String(), `"path":"whiteboards/Kitchen.excalidraw"`) {
		t.Fatalf("list after move = %d, %s", list.Code, list.Body.String())
	}
	noteAfter := client.do(http.MethodGet, "/api/v1/notes/by-path?path=inbox/Note.md", "")
	if noteAfter.Code != http.StatusOK {
		t.Fatalf("get note = %d, %s", noteAfter.Code, noteAfter.Body.String())
	}
	var gotNote struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal(noteAfter.Body.Bytes(), &gotNote); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotNote.Content, "![[Plan.excalidraw]]") || !strings.Contains(gotNote.Content, "![[inbox/Plan.excalidraw]]") {
		t.Fatalf("note content after rewrite = %q", gotNote.Content)
	}

	taken := client.do(http.MethodPost, "/api/v1/whiteboards", `{"path":"inbox/Taken"}`)
	if taken.Code != http.StatusCreated {
		t.Fatalf("create taken = %d, %s", taken.Code, taken.Body.String())
	}
	if rec := client.do(http.MethodPost, "/api/v1/whiteboards/move",
		`{"path":"inbox/Plan.excalidraw","new_path":"inbox/Taken.excalidraw"}`); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "whiteboard_exists") {
		t.Fatalf("move onto existing = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodPost, "/api/v1/whiteboards/move",
		`{"path":"inbox/Missing.excalidraw","new_path":"inbox/Other.excalidraw"}`); rec.Code != http.StatusNotFound ||
		!strings.Contains(rec.Body.String(), "whiteboard_not_found") {
		t.Fatalf("move missing = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodPost, "/api/v1/whiteboards/move", `{"path":"inbox/Plan.excalidraw"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("move without new_path = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodPost, "/api/v1/whiteboards/move?bogus=1",
		`{"path":"inbox/Plan.excalidraw","new_path":"inbox/Other.excalidraw"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("move unknown query = %d, %s", rec.Code, rec.Body.String())
	}
}

func TestWhiteboardsDeleteFlow(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	created := client.do(http.MethodPost, "/api/v1/whiteboards", `{"path":"whiteboards/Scratch"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d, %s", created.Code, created.Body.String())
	}
	var summary struct {
		Path string `json:"path"`
		ETag string `json:"etag"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	boardURL := "/api/v1/whiteboards/whiteboards/Scratch.excalidraw"

	if rec := client.do(http.MethodDelete, boardURL, ""); rec.Code != http.StatusPreconditionRequired ||
		!strings.Contains(rec.Body.String(), "if_match_required") {
		t.Fatalf("delete without If-Match = %d, %s", rec.Code, rec.Body.String())
	}
	stale := `"` + strings.Repeat("0", 64) + `"`
	if rec := client.doRaw(http.MethodDelete, boardURL, "", map[string]string{"If-Match": stale}); rec.Code != http.StatusPreconditionFailed ||
		!strings.Contains(rec.Body.String(), "etag_mismatch") || rec.Header().Get("ETag") != summary.ETag {
		t.Fatalf("stale delete = %d, %s, etag=%q", rec.Code, rec.Body.String(), rec.Header().Get("ETag"))
	}
	if rec := client.doRaw(http.MethodDelete, boardURL+"?bogus=1", "", map[string]string{"If-Match": summary.ETag}); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "unknown_query_parameter") {
		t.Fatalf("delete unknown query = %d, %s", rec.Code, rec.Body.String())
	}

	deleted := client.doRaw(http.MethodDelete, boardURL, "", map[string]string{"If-Match": summary.ETag})
	if deleted.Code != http.StatusOK {
		t.Fatalf("delete = %d, %s", deleted.Code, deleted.Body.String())
	}
	var result boards.DeleteResult
	if err := json.Unmarshal(deleted.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Deleted || !strings.HasPrefix(result.TrashPath, ".lewnotes/trash/") {
		t.Fatalf("delete result = %+v", result)
	}
	if rec := client.do(http.MethodGet, boardURL, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete = %d, want 404", rec.Code)
	}
	list := client.do(http.MethodGet, "/api/v1/whiteboards", "")
	if list.Code != http.StatusOK || strings.Contains(list.Body.String(), "Scratch.excalidraw") {
		t.Fatalf("list after delete = %d, %s", list.Code, list.Body.String())
	}
	if rec := client.doRaw(http.MethodDelete, boardURL, "", map[string]string{"If-Match": `"*"`}); rec.Code != http.StatusNotFound {
		t.Fatalf("delete missing = %d, %s", rec.Code, rec.Body.String())
	}
}

func TestTreeMarksTodoFiles(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)
	todo := client.do(http.MethodPost, "/api/v1/todos", `{"file":"todos/todo.md","text":"Water plants"}`)
	if todo.Code != http.StatusCreated {
		t.Fatalf("add todo = %d, %s", todo.Code, todo.Body.String())
	}
	rootTodo := client.do(http.MethodPost, "/api/v1/todos", `{"file":"todo.md","text":"Root task"}`)
	if rootTodo.Code != http.StatusCreated {
		t.Fatalf("add root todo = %d, %s", rootTodo.Code, rootTodo.Body.String())
	}
	nope := client.do(http.MethodPost, "/api/v1/notes", `{"path":"inbox/Regular.md","content":"# Regular\n"}`)
	if nope.Code != http.StatusCreated {
		t.Fatalf("create note = %d, %s", nope.Code, nope.Body.String())
	}
	res := client.do(http.MethodGet, "/api/v1/tree?depth=5", "")
	if res.Code != http.StatusOK {
		t.Fatalf("tree = %d, %s", res.Code, res.Body.String())
	}
	var body struct {
		Tree []struct {
			Path     string `json:"path"`
			Todo     bool   `json:"todo"`
			Children []struct {
				Path string `json:"path"`
				Todo bool   `json:"todo"`
			} `json:"children"`
		} `json:"tree"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	flags := map[string]bool{}
	for _, node := range body.Tree {
		flags[node.Path] = node.Todo
		for _, child := range node.Children {
			flags[child.Path] = child.Todo
		}
	}
	if !flags["todo.md"] || !flags["todos/todo.md"] {
		t.Fatalf("todo flags = %+v, tree = %s", flags, res.Body.String())
	}
}

func TestSearchIncludesWhiteboards(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	if rec := client.do(http.MethodPost, "/api/v1/notes",
		`{"path":"inbox/Kitchen.md","content":`+mustJSON(t, "---\ntags: [home]\n---\n# Kitchen\nPlan the remodel.\n")+"}"); rec.Code != http.StatusCreated {
		t.Fatalf("create note = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodPost, "/api/v1/whiteboards", `{"path":"whiteboards/Kitchen Plan"}`); rec.Code != http.StatusCreated {
		t.Fatalf("create board = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodPost, "/api/v1/whiteboards", `{"path":"whiteboards/Garden"}`); rec.Code != http.StatusCreated {
		t.Fatalf("create garden board = %d, %s", rec.Code, rec.Body.String())
	}

	type searchPage struct {
		Hits       []searchHit `json:"hits"`
		Total      int         `json:"total"`
		NextCursor string      `json:"next_cursor"`
	}
	searchWithLimit := func(query, limit string) searchPage {
		t.Helper()
		target := "/api/v1/search?q=" + url.QueryEscape(query)
		if limit != "" {
			target += "&limit=" + limit
		}
		rec := client.do(http.MethodGet, target, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("search %q = %d, %s", query, rec.Code, rec.Body.String())
		}
		var page searchPage
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatalf("decode search %q: %v", query, err)
		}
		return page
	}
	search := func(query string) searchPage {
		t.Helper()
		return searchWithLimit(query, "")
	}

	page := search("kitchen plan")
	if page.Total != 2 || len(page.Hits) != 2 {
		t.Fatalf("search kitchen plan = %+v", page)
	}
	if page.Hits[0].Type != "note" || page.Hits[0].Path != "inbox/Kitchen.md" {
		t.Fatalf("first hit = %+v, want note", page.Hits[0])
	}
	board := page.Hits[1]
	if board.Type != "whiteboard" || board.Path != "whiteboards/Kitchen Plan.excalidraw" ||
		board.Title != "Kitchen Plan" || board.ID != "" || len(board.Tags) != 0 ||
		!strings.Contains(board.Snippet, "<mark>Kitchen</mark>") {
		t.Fatalf("whiteboard hit = %+v", board)
	}

	// Note-only filters must not leak whiteboards.
	page = search("tag:home kitchen")
	if page.Total != 1 || len(page.Hits) != 1 || page.Hits[0].Type != "note" {
		t.Fatalf("tag-filtered search = %+v", page)
	}
	// path: narrows both notes and whiteboards.
	page = search("path:whiteboards/ kitchen")
	if page.Total != 1 || len(page.Hits) != 1 || page.Hits[0].Type != "whiteboard" {
		t.Fatalf("path-filtered search = %+v", page)
	}

	// Pagination walks notes first, then whiteboards without skipping any hit.
	first := searchWithLimit("kitchen", "1")
	if first.Total != 2 || len(first.Hits) != 1 || first.Hits[0].Type != "note" || first.NextCursor == "" {
		t.Fatalf("first page = %+v", first)
	}
	rec := client.do(http.MethodGet, "/api/v1/search?q="+url.QueryEscape("kitchen")+"&limit=1&cursor="+url.QueryEscape(first.NextCursor), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("second page = %d, %s", rec.Code, rec.Body.String())
	}
	var secondPage searchPage
	if err := json.Unmarshal(rec.Body.Bytes(), &secondPage); err != nil {
		t.Fatal(err)
	}
	if secondPage.Total != 2 || len(secondPage.Hits) != 1 || secondPage.Hits[0].Type != "whiteboard" ||
		secondPage.Hits[0].Path != "whiteboards/Kitchen Plan.excalidraw" || secondPage.NextCursor != "" {
		t.Fatalf("second page = %+v", secondPage)
	}

	// Renaming a board updates what search returns.
	if rec := client.do(http.MethodPost, "/api/v1/whiteboards/move",
		`{"path":"whiteboards/Kitchen Plan.excalidraw","new_path":"inbox/Updated Plan"}`); rec.Code != http.StatusOK {
		t.Fatalf("move board = %d, %s", rec.Code, rec.Body.String())
	}
	page = search("kitchen")
	if page.Total != 1 || len(page.Hits) != 1 || page.Hits[0].Type != "note" {
		t.Fatalf("search after rename = %+v", page)
	}
	page = search("updated plan")
	if page.Total != 1 || len(page.Hits) != 1 || page.Hits[0].Type != "whiteboard" ||
		page.Hits[0].Path != "inbox/Updated Plan.excalidraw" {
		t.Fatalf("search moved board = %+v", page)
	}
}

func TestWhiteboardsEncodedPath(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	created := client.do(http.MethodPost, "/api/v1/whiteboards", `{"path":"whiteboards/Kitchen Plans"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create = %d, %s", created.Code, created.Body.String())
	}
	boardURL := "/api/v1/whiteboards/" + (&url.URL{Path: "whiteboards/Kitchen Plans.excalidraw"}).EscapedPath()
	if rec := client.do(http.MethodGet, boardURL, ""); rec.Code != http.StatusOK {
		t.Fatalf("encoded get = %d, %s", rec.Code, rec.Body.String())
	}
}
