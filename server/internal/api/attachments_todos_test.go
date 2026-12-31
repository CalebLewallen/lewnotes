package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

var testPNG = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDRapi-test-image")

func (c *testClient) upload(t *testing.T, path, folder, filename string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if folder != "" {
		if err := mw.WriteField("folder", folder); err != nil {
			t.Fatal(err)
		}
	}
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if c.session != nil {
		req.AddCookie(c.session)
	}
	if c.csrf != "" {
		req.Header.Set("X-Lewnotes-CSRF", c.csrf)
	}
	rec := httptest.NewRecorder()
	c.env.handler.ServeHTTP(rec, req)
	return rec
}

func TestAttachmentsAPIFlow(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	uploaded := client.upload(t, "/api/v1/attachments", "notes/kitchen", "Kitchen Sketch.png", testPNG)
	if uploaded.Code != http.StatusCreated {
		t.Fatalf("upload = %d, body = %s", uploaded.Code, uploaded.Body.String())
	}
	var attachment struct {
		Path     string `json:"path"`
		Markdown string `json:"markdown"`
		SHA256   string `json:"sha256"`
		Size     int64  `json:"size"`
		MIME     string `json:"mime"`
	}
	if err := json.Unmarshal(uploaded.Body.Bytes(), &attachment); err != nil {
		t.Fatal(err)
	}
	if attachment.Path != "attachments/notes/kitchen/Kitchen Sketch.png" ||
		attachment.Markdown != "![["+attachment.Path+"]]" ||
		attachment.MIME != "image/png" || attachment.Size != int64(len(testPNG)) || len(attachment.SHA256) != 64 {
		t.Fatalf("attachment = %+v", attachment)
	}

	uploaded2 := client.upload(t, "/api/v1/attachments", "notes/kitchen", "Kitchen Sketch.png", testPNG)
	if uploaded2.Code != http.StatusCreated || !strings.Contains(uploaded2.Body.String(), "-1.png") {
		t.Fatalf("collision upload = %d, body = %s", uploaded2.Code, uploaded2.Body.String())
	}

	list := client.do(http.MethodGet, "/api/v1/attachments", "")
	if list.Code != http.StatusOK {
		t.Fatalf("list = %d, body = %s", list.Code, list.Body.String())
	}
	var listed struct {
		Attachments []struct {
			Path     string `json:"path"`
			Orphaned bool   `json:"orphaned"`
		} `json:"attachments"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if listed.Total != 2 || !listed.Attachments[0].Orphaned || !listed.Attachments[1].Orphaned {
		t.Fatalf("list = %+v", listed)
	}

	note := createNoteAPI(t, client, "inbox/Kitchen", "# Kitchen\n\n"+attachment.Markdown+"\n")
	if rec := client.do(http.MethodGet, "/api/v1/attachments?orphaned=false", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"total":1`) || !strings.Contains(rec.Body.String(), attachment.Path) {
		t.Errorf("referenced attachments = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodGet, "/api/v1/attachments?orphaned=true", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"total":1`) {
		t.Errorf("orphaned attachments = %d, %s", rec.Code, rec.Body.String())
	}
	// The stored file is served by the raw files endpoint.
	file := client.do(http.MethodGet, "/api/v1/files/"+strings.ReplaceAll(attachment.Path, " ", "%20"), "")
	if file.Code != http.StatusOK || !bytes.Equal(file.Body.Bytes(), testPNG) {
		t.Errorf("GET file = %d, bytes %q", file.Code, file.Body.Bytes())
	}

	deleted := client.doRaw(http.MethodDelete, "/api/v1/notes/"+note.ID, "", map[string]string{"If-Match": note.ETag})
	if deleted.Code != http.StatusOK {
		t.Fatalf("delete note = %d, %s", deleted.Code, deleted.Body.String())
	}
	if rec := client.do(http.MethodGet, "/api/v1/attachments?orphaned=true", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"total":2`) {
		t.Errorf("post-delete orphan list = %d, %s", rec.Code, rec.Body.String())
	}

	// Unsupported MIME type and bad folder are explicit errors.
	if rec := client.upload(t, "/api/v1/attachments", "", "blob.bin", []byte{0, 1, 2, 3, 4, 5, 6, 7, 0xff}); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("unsupported mime = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.upload(t, "/api/v1/attachments", "../escape", "note.txt", []byte("hello")); rec.Code != http.StatusBadRequest {
		t.Errorf("traversal folder = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodGet, "/api/v1/attachments?bogus=1", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown query = %d, want 400", rec.Code)
	}
}

func TestAttachmentDeleteAPIFlow(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	uploaded := client.upload(t, "/api/v1/attachments", "notes/kitchen", "Kitchen Sketch.png", testPNG)
	if uploaded.Code != http.StatusCreated {
		t.Fatalf("upload = %d, body = %s", uploaded.Code, uploaded.Body.String())
	}
	var attachment struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(uploaded.Body.Bytes(), &attachment); err != nil {
		t.Fatal(err)
	}
	escaped := strings.ReplaceAll(attachment.Path, " ", "%20")
	infoRec := client.do(http.MethodGet, "/api/v1/attachments/"+escaped, "")
	if infoRec.Code != http.StatusOK {
		t.Fatalf("attachment info = %d, %s", infoRec.Code, infoRec.Body.String())
	}
	var info struct {
		Path string `json:"path"`
		ETag string `json:"etag"`
	}
	if err := json.Unmarshal(infoRec.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info.Path != attachment.Path || info.ETag == "" || infoRec.Header().Get("ETag") != info.ETag {
		t.Fatalf("attachment info = %+v, header etag = %q", info, infoRec.Header().Get("ETag"))
	}
	if rec := client.do(http.MethodDelete, "/api/v1/attachments/"+escaped, ""); rec.Code != http.StatusPreconditionRequired {
		t.Errorf("delete attachment without If-Match = %d, want 428", rec.Code)
	}
	stale := client.doRaw(http.MethodDelete, "/api/v1/attachments/"+escaped, "", map[string]string{"If-Match": `"stale"`})
	if stale.Code != http.StatusPreconditionFailed || stale.Header().Get("ETag") != info.ETag {
		t.Errorf("delete attachment with stale ETag = %d, etag %q", stale.Code, stale.Header().Get("ETag"))
	}
	if rec := client.do(http.MethodGet, "/api/v1/attachments/inbox/Kitchen.md", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("attachment info for note = %d, want 400", rec.Code)
	}

	deleted := client.doRaw(http.MethodDelete, "/api/v1/attachments/"+escaped, "", map[string]string{"If-Match": info.ETag})
	if deleted.Code != http.StatusOK {
		t.Fatalf("delete attachment = %d, %s", deleted.Code, deleted.Body.String())
	}
	var result struct {
		Deleted   bool   `json:"deleted"`
		Path      string `json:"path"`
		TrashPath string `json:"trash_path"`
	}
	if err := json.Unmarshal(deleted.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Deleted || result.Path != attachment.Path || !strings.HasPrefix(result.TrashPath, ".lewnotes/trash/") {
		t.Fatalf("delete attachment result = %+v", result)
	}
	if rec := client.do(http.MethodGet, "/api/v1/attachments/"+escaped, ""); rec.Code != http.StatusNotFound {
		t.Errorf("attachment info after delete = %d, want 404", rec.Code)
	}
	if rec := client.do(http.MethodGet, "/api/v1/files/"+escaped, ""); rec.Code != http.StatusNotFound {
		t.Errorf("file after delete = %d, want 404", rec.Code)
	}
	if rec := client.do(http.MethodGet, "/api/v1/attachments", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"total":0`) {
		t.Errorf("attachments after delete = %d, %s", rec.Code, rec.Body.String())
	}

	trashRec := client.do(http.MethodGet, "/api/v1/trash", "")
	if trashRec.Code != http.StatusOK {
		t.Fatalf("list trash = %d, %s", trashRec.Code, trashRec.Body.String())
	}
	var trashList struct {
		Items []struct {
			Name         string `json:"name"`
			OriginalPath string `json:"original_path"`
			Kind         string `json:"kind"`
			ETag         string `json:"etag"`
		} `json:"items"`
		Total int `json:"total"`
	}
	if err := json.Unmarshal(trashRec.Body.Bytes(), &trashList); err != nil {
		t.Fatal(err)
	}
	if trashList.Total != 1 || trashList.Items[0].OriginalPath != attachment.Path || trashList.Items[0].Kind != "file" {
		t.Fatalf("trash list = %+v", trashList)
	}
	item := trashList.Items[0]
	restoreURL := "/api/v1/trash/" + url.PathEscape(item.Name) + "/restore"
	restored := client.doRaw(http.MethodPost, restoreURL, "", map[string]string{"If-Match": item.ETag})
	if restored.Code != http.StatusOK || !strings.Contains(restored.Body.String(), `"path":"`+attachment.Path+`"`) {
		t.Fatalf("restore attachment = %d, %s", restored.Code, restored.Body.String())
	}
	if rec := client.do(http.MethodGet, "/api/v1/attachments", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"total":1`) || !strings.Contains(rec.Body.String(), attachment.Path) {
		t.Errorf("attachments after restore = %d, %s", rec.Code, rec.Body.String())
	}
	if file := client.do(http.MethodGet, "/api/v1/files/"+escaped, ""); file.Code != http.StatusOK || !bytes.Equal(file.Body.Bytes(), testPNG) {
		t.Errorf("restored file = %d", file.Code)
	}
}

func TestAttachmentsAPITooLarge(t *testing.T) {
	env := newTestEnvWithAttachmentLimit(t, 20, 4)
	client := env.anon()
	client.setup(t)
	rec := client.upload(t, "/api/v1/attachments", "", "big.png", testPNG)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload = %d, body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "too_large") && !strings.Contains(rec.Body.String(), "exceeds") {
		t.Errorf("oversized problem = %s", rec.Body.String())
	}
}

func TestTodosAPIFlow(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	add := client.do(http.MethodPost, "/api/v1/todos",
		`{"file":"todo.md","text":"Call plumber +home @errands due:2026-01-12"}`)
	if add.Code != http.StatusCreated {
		t.Fatalf("add todo = %d, body = %s", add.Code, add.Body.String())
	}
	var added struct {
		Todo struct {
			Path     string `json:"path"`
			Line     int    `json:"line"`
			LineHash string `json:"line_hash"`
			Raw      string `json:"raw"`
			Fields   struct {
				Projects []string `json:"projects"`
				Contexts []string `json:"contexts"`
				Due      string   `json:"due"`
			} `json:"fields"`
		} `json:"todo"`
		ETag string `json:"etag"`
	}
	if err := json.Unmarshal(add.Body.Bytes(), &added); err != nil {
		t.Fatal(err)
	}
	if added.Todo.Path != "todo.md" || added.Todo.Line != 4 || added.ETag == "" ||
		added.Todo.Fields.Due != "2026-01-12" || len(added.Todo.Fields.Projects) != 1 || len(added.Todo.Fields.Contexts) != 1 {
		t.Fatalf("added = %+v", added)
	}

	// Existing file mutations require If-Match.
	if rec := client.do(http.MethodPost, "/api/v1/todos",
		`{"file":"todo.md","text":"Second task"}`); rec.Code != http.StatusPreconditionRequired {
		t.Errorf("add without If-Match = %d, want 428", rec.Code)
	}
	stale := client.doRaw(http.MethodPost, "/api/v1/todos",
		`{"file":"todo.md","text":"Second task"}`,
		map[string]string{"If-Match": `"stale"`})
	if stale.Code != http.StatusPreconditionFailed || stale.Header().Get("ETag") != added.ETag {
		t.Errorf("add stale = %d, etag %q", stale.Code, stale.Header().Get("ETag"))
	}
	second := client.doRaw(http.MethodPost, "/api/v1/todos",
		`{"file":"todo.md","text":"(A) Fix door +home"}`,
		map[string]string{"If-Match": added.ETag})
	if second.Code != http.StatusCreated {
		t.Fatalf("add second = %d, %s", second.Code, second.Body.String())
	}
	var addedSecond struct {
		Todo struct {
			Line     int    `json:"line"`
			LineHash string `json:"line_hash"`
		} `json:"todo"`
		ETag string `json:"etag"`
	}
	if err := json.Unmarshal(second.Body.Bytes(), &addedSecond); err != nil {
		t.Fatal(err)
	}

	list := client.do(http.MethodGet, "/api/v1/todos?project=home", "")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"total":2`) {
		t.Errorf("list project = %d, %s", list.Code, list.Body.String())
	}
	if rec := client.do(http.MethodGet, "/api/v1/todos?status=bogus", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("bad status = %d, want 400", rec.Code)
	}
	if rec := client.do(http.MethodGet, "/api/v1/todos?bogus=1", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown query = %d, want 400", rec.Code)
	}

	patchBody := `{"file":"todo.md","line":` + itoa(added.Todo.Line) + `,"line_hash":"` + added.Todo.LineHash + `","set":{"completed":true}}`
	if rec := client.do(http.MethodPatch, "/api/v1/todos", patchBody); rec.Code != http.StatusPreconditionRequired {
		t.Errorf("patch without If-Match = %d, want 428", rec.Code)
	}
	staleHash := client.doRaw(http.MethodPatch, "/api/v1/todos",
		`{"file":"todo.md","line":`+itoa(added.Todo.Line)+`,"line_hash":"deadbeef","set":{"completed":true}}`,
		map[string]string{"If-Match": addedSecond.ETag})
	if staleHash.Code != http.StatusConflict || !strings.Contains(staleHash.Body.String(), "todo_line_conflict") {
		t.Errorf("patch stale line hash = %d, %s", staleHash.Code, staleHash.Body.String())
	}
	patched := client.doRaw(http.MethodPatch, "/api/v1/todos", patchBody,
		map[string]string{"If-Match": addedSecond.ETag})
	if patched.Code != http.StatusOK {
		t.Fatalf("patch = %d, %s", patched.Code, patched.Body.String())
	}
	var patchedResult struct {
		Todo struct {
			Raw    string `json:"raw"`
			Fields struct {
				Completed bool `json:"completed"`
			} `json:"fields"`
		} `json:"todo"`
		ETag string `json:"etag"`
	}
	if err := json.Unmarshal(patched.Body.Bytes(), &patchedResult); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(patchedResult.Todo.Raw, "x ") || !patchedResult.Todo.Fields.Completed || patchedResult.ETag == addedSecond.ETag {
		t.Errorf("patched = %+v", patchedResult)
	}

	open := client.do(http.MethodGet, "/api/v1/todos", "")
	if open.Code != http.StatusOK || !strings.Contains(open.Body.String(), `"total":1`) {
		t.Errorf("open list = %d, %s", open.Code, open.Body.String())
	}
	done := client.do(http.MethodGet, "/api/v1/todos?status=done", "")
	if done.Code != http.StatusOK || !strings.Contains(done.Body.String(), `"total":1`) {
		t.Errorf("done list = %d, %s", done.Code, done.Body.String())
	}

	projects := client.do(http.MethodGet, "/api/v1/todos/projects", "")
	if projects.Code != http.StatusOK || !strings.Contains(projects.Body.String(), `"name":"home"`) {
		t.Errorf("projects = %d, %s", projects.Code, projects.Body.String())
	}
	contexts := client.do(http.MethodGet, "/api/v1/todos/contexts", "")
	if contexts.Code != http.StatusOK || !strings.Contains(contexts.Body.String(), `"name":"errands"`) {
		t.Errorf("contexts = %d, %s", contexts.Code, contexts.Body.String())
	}

	// Move the open second line to another todo file.
	moveBody := `{"file":"todo.md","line":` + itoa(addedSecond.Todo.Line) + `,"line_hash":"` + addedSecond.Todo.LineHash + `","to_file":"todos/garden.md"}`
	moved := client.doRaw(http.MethodPost, "/api/v1/todos/move", moveBody,
		map[string]string{"If-Match": patchedResult.ETag})
	if moved.Code != http.StatusOK || !strings.Contains(moved.Body.String(), `"to":"todos/garden.md"`) ||
		!strings.Contains(moved.Body.String(), "Fix door +home") {
		t.Errorf("move = %d, %s", moved.Code, moved.Body.String())
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	if neg {
		return "-" + string(digits)
	}
	return string(digits)
}

func searchTodosAPI(t *testing.T, client *testClient, query string) struct {
	Hits []struct {
		ID       string   `json:"id"`
		Path     string   `json:"path"`
		Title    string   `json:"title"`
		Snippet  string   `json:"snippet"`
		Tags     []string `json:"tags"`
		Type     string   `json:"type"`
		Line     int      `json:"line"`
		LineHash string   `json:"line_hash"`
		Raw      string   `json:"raw"`
		Fields   *struct {
			Completed bool     `json:"completed"`
			Priority  string   `json:"priority"`
			Projects  []string `json:"projects"`
			Contexts  []string `json:"contexts"`
			Due       string   `json:"due"`
		} `json:"fields"`
	} `json:"hits"`
	Total      int    `json:"total"`
	NextCursor string `json:"next_cursor"`
} {
	t.Helper()
	rec := client.do(http.MethodGet, "/api/v1/search?q="+url.QueryEscape(query), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("search %q = %d, body = %s", query, rec.Code, rec.Body.String())
	}
	var out struct {
		Hits []struct {
			ID       string   `json:"id"`
			Path     string   `json:"path"`
			Title    string   `json:"title"`
			Snippet  string   `json:"snippet"`
			Tags     []string `json:"tags"`
			Type     string   `json:"type"`
			Line     int      `json:"line"`
			LineHash string   `json:"line_hash"`
			Raw      string   `json:"raw"`
			Fields   *struct {
				Completed bool     `json:"completed"`
				Priority  string   `json:"priority"`
				Projects  []string `json:"projects"`
				Contexts  []string `json:"contexts"`
				Due       string   `json:"due"`
			} `json:"fields"`
		} `json:"hits"`
		Total      int    `json:"total"`
		NextCursor string `json:"next_cursor"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSearchTodoHitsAndFiltersAPI(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	type addResult struct {
		Todo struct {
			Path     string `json:"path"`
			Line     int    `json:"line"`
			LineHash string `json:"line_hash"`
			Raw      string `json:"raw"`
		} `json:"todo"`
		ETag string `json:"etag"`
	}
	addTodo := func(text, etag string) addResult {
		t.Helper()
		headers := map[string]string{}
		if etag != "" {
			headers["If-Match"] = etag
		}
		rec := client.doRaw(http.MethodPost, "/api/v1/todos",
			`{"file":"todo.md","text":`+mustJSON(t, text)+`}`, headers)
		if rec.Code != http.StatusCreated {
			t.Fatalf("add %q = %d, body = %s", text, rec.Code, rec.Body.String())
		}
		var out addResult
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	first := addTodo("(A) Call plumber +home @errands due:2026-11-01", "")
	second := addTodo("Write report +work @computer due:2026-12-15", first.ETag)
	third := addTodo("Read book +home @computer", second.ETag)
	addTodo("x 2026-11-02 2026-11-01 Order part +home", third.ETag)

	overdue := searchTodosAPI(t, client, "todo:overdue")
	if overdue.Total != 1 || len(overdue.Hits) != 1 {
		t.Fatalf("todo:overdue = %+v", overdue)
	}
	hit := overdue.Hits[0]
	if hit.Type != "todo" || hit.Path != "todo.md" || hit.Line != first.Todo.Line ||
		hit.ID != "" || hit.LineHash != first.Todo.LineHash || hit.Raw != first.Todo.Raw ||
		hit.Fields == nil || hit.Fields.Completed || hit.Fields.Due != "2026-11-01" ||
		len(hit.Fields.Projects) != 1 || hit.Fields.Projects[0] != "home" ||
		len(hit.Tags) != 0 || hit.Title == "" {
		t.Fatalf("overdue hit = %+v (fields %+v)", hit, hit.Fields)
	}

	open := searchTodosAPI(t, client, "todo:open")
	if open.Total != 3 || len(open.Hits) != 3 {
		t.Fatalf("todo:open = %+v", open)
	}
	done := searchTodosAPI(t, client, "todo:done")
	if done.Total != 1 || done.Hits[0].Fields == nil || !done.Hits[0].Fields.Completed {
		t.Fatalf("todo:done = %+v", done)
	}
	home := searchTodosAPI(t, client, "project:home")
	if home.Total != 3 || len(home.Hits) != 3 {
		t.Fatalf("project:home = %+v", home)
	}
	homeOpen := searchTodosAPI(t, client, "project:home todo:open")
	if homeOpen.Total != 2 {
		t.Fatalf("project:home todo:open = %+v", homeOpen)
	}
	computer := searchTodosAPI(t, client, "context:computer")
	if computer.Total != 2 {
		t.Fatalf("context:computer = %+v", computer)
	}
	notWork := searchTodosAPI(t, client, "-project:work")
	if notWork.Total != 3 {
		t.Fatalf("-project:work = %+v", notWork)
	}
	text := searchTodosAPI(t, client, "todo:open plumber")
	if text.Total != 1 || len(text.Hits) != 1 || !strings.Contains(text.Hits[0].Snippet, "<mark>plumber</mark>") {
		t.Fatalf("todo:open plumber = %+v", text)
	}
	if noteHits := searchTodosAPI(t, client, "plumber"); noteHits.Total != 1 || noteHits.Hits[0].Type != "note" {
		t.Fatalf("free-text note search = %+v", noteHits)
	}

	// Pagination shares the note search cursor format.
	page := searchTodosAPI(t, client, "todo:open")
	if page.Total != 3 {
		t.Fatalf("page total = %d", page.Total)
	}
	firstPageRec := client.do(http.MethodGet, "/api/v1/search?q="+url.QueryEscape("todo:open")+"&limit=1", "")
	if firstPageRec.Code != http.StatusOK {
		t.Fatalf("paged search = %d, %s", firstPageRec.Code, firstPageRec.Body.String())
	}
	var paged struct {
		Hits       []json.RawMessage `json:"hits"`
		Total      int               `json:"total"`
		NextCursor string            `json:"next_cursor"`
	}
	if err := json.Unmarshal(firstPageRec.Body.Bytes(), &paged); err != nil {
		t.Fatal(err)
	}
	if len(paged.Hits) != 1 || paged.Total != 3 || paged.NextCursor == "" {
		t.Fatalf("first page = %+v", paged)
	}
	secondPageRec := client.do(http.MethodGet, "/api/v1/search?q="+url.QueryEscape("todo:open")+"&limit=1&cursor="+url.QueryEscape(paged.NextCursor), "")
	if secondPageRec.Code != http.StatusOK || !strings.Contains(secondPageRec.Body.String(), `"line":`) {
		t.Fatalf("second page = %d, %s", secondPageRec.Code, secondPageRec.Body.String())
	}

	for _, query := range []string{"todo:later", "todo:open tag:home", "todo:open is:unresolved", "todo:open has:embed"} {
		rec := client.do(http.MethodGet, "/api/v1/search?q="+url.QueryEscape(query), "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("search %q = %d, want 400; body = %s", query, rec.Code, rec.Body.String())
		}
	}

	// Completing a line through PATCH updates search immediately.
	noteRec := client.do(http.MethodGet, "/api/v1/notes/by-path?path=todo.md", "")
	if noteRec.Code != http.StatusOK {
		t.Fatalf("get todo note = %d, %s", noteRec.Code, noteRec.Body.String())
	}
	noteETag := noteRec.Header().Get("ETag")
	if noteETag == "" {
		t.Fatal("todo note ETag header is empty")
	}
	patchBody := `{"file":"todo.md","line":` + itoa(second.Todo.Line) + `,"line_hash":"` + second.Todo.LineHash + `","set":{"completed":true}}`
	patched := client.doRaw(http.MethodPatch, "/api/v1/todos", patchBody, map[string]string{"If-Match": noteETag})
	if patched.Code != http.StatusOK {
		t.Fatalf("patch = %d, %s", patched.Code, patched.Body.String())
	}
	if openAfter := searchTodosAPI(t, client, "todo:open"); openAfter.Total != 2 {
		t.Errorf("todo:open after patch = %+v", openAfter)
	}
	if doneAfter := searchTodosAPI(t, client, "todo:done"); doneAfter.Total != 2 {
		t.Errorf("todo:done after patch = %+v", doneAfter)
	}
}

func TestSearchRejectsIncompatibleTodoFilters(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)
	for _, query := range []string{"tag:home project:home", "is:unresolved todo:open", "has:embed context:home"} {
		rec := client.do(http.MethodGet, "/api/v1/search?q="+url.QueryEscape(query), "")
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_query") {
			t.Errorf("search %q = %d, %s; want 400 invalid_query", query, rec.Code, rec.Body.String())
		}
	}
}

func TestAttachmentListIndexedAndRebuiltByScanner(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	uploaded := client.upload(t, "/api/v1/attachments", "notes/kitchen", "Kitchen Sketch.png", testPNG)
	if uploaded.Code != http.StatusCreated {
		t.Fatalf("upload = %d, %s", uploaded.Code, uploaded.Body.String())
	}
	before := client.do(http.MethodGet, "/api/v1/attachments", "")
	if before.Code != http.StatusOK || !strings.Contains(before.Body.String(), `"total":1`) {
		t.Fatalf("before = %d, %s", before.Code, before.Body.String())
	}

	// The list is served from the metadata table, not by walking the folder.
	if _, err := env.ix.DB().Exec(`DELETE FROM attachments`); err != nil {
		t.Fatal(err)
	}
	if wiped := client.do(http.MethodGet, "/api/v1/attachments", ""); wiped.Code != http.StatusOK ||
		!strings.Contains(wiped.Body.String(), `"total":0`) {
		t.Fatalf("list after deleting metadata = %d, %s", wiped.Code, wiped.Body.String())
	}

	// A scan rebuilds the metadata and the orphan flag from files and links.
	if _, err := env.scanner.Run(context.Background(), true); err != nil {
		t.Fatalf("scanner.Run() error = %v", err)
	}
	after := client.do(http.MethodGet, "/api/v1/attachments", "")
	if after.Code != http.StatusOK || after.Body.String() != before.Body.String() {
		t.Errorf("rebuilt list = %d, %s; want %s", after.Code, after.Body.String(), before.Body.String())
	}
}
