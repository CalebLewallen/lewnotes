package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestDirectoryDeleteAPIFlow(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	if rec := client.do(http.MethodPost, "/api/v1/dirs", `{"path":"projects"}`); rec.Code != http.StatusCreated {
		t.Fatalf("create dir = %d, %s", rec.Code, rec.Body.String())
	}
	note := createNoteAPI(t, client, "projects/A.md", "# A\n")
	board := client.do(http.MethodPost, "/api/v1/whiteboards", `{"path":"projects/Board"}`)
	if board.Code != http.StatusCreated {
		t.Fatalf("create board = %d, %s", board.Code, board.Body.String())
	}

	infoRec := client.do(http.MethodGet, "/api/v1/dirs/projects", "")
	if infoRec.Code != http.StatusOK {
		t.Fatalf("dir info = %d, %s", infoRec.Code, infoRec.Body.String())
	}
	var info struct {
		Path string `json:"path"`
		ETag string `json:"etag"`
	}
	if err := json.Unmarshal(infoRec.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info.Path != "projects" || info.ETag == "" {
		t.Fatalf("dir info = %+v", info)
	}
	if rec := client.do(http.MethodDelete, "/api/v1/dirs/projects", ""); rec.Code != http.StatusPreconditionRequired {
		t.Errorf("delete dir without If-Match = %d, want 428", rec.Code)
	}
	if rec := client.doRaw(http.MethodDelete, "/api/v1/dirs/projects", "", map[string]string{"If-Match": `"stale"`}); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("delete dir with stale ETag = %d, want 412", rec.Code)
	}

	deleted := client.doRaw(http.MethodDelete, "/api/v1/dirs/projects", "", map[string]string{"If-Match": info.ETag})
	if deleted.Code != http.StatusOK {
		t.Fatalf("delete dir = %d, %s", deleted.Code, deleted.Body.String())
	}
	var result struct {
		Deleted            bool   `json:"deleted"`
		Path               string `json:"path"`
		TrashPath          string `json:"trash_path"`
		NotesDeleted       int    `json:"notes_deleted"`
		WhiteboardsDeleted int    `json:"whiteboards_deleted"`
	}
	if err := json.Unmarshal(deleted.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !result.Deleted || result.Path != "projects" || !strings.HasPrefix(result.TrashPath, ".lewnotes/trash/") ||
		result.NotesDeleted != 1 || result.WhiteboardsDeleted != 1 {
		t.Fatalf("delete dir result = %+v", result)
	}
	if rec := client.do(http.MethodGet, "/api/v1/notes/"+note.ID, ""); rec.Code != http.StatusNotFound {
		t.Errorf("deleted note = %d, want 404", rec.Code)
	}
	if rec := client.do(http.MethodGet, "/api/v1/whiteboards", ""); rec.Code != http.StatusOK ||
		strings.Contains(rec.Body.String(), "projects/Board.excalidraw") {
		t.Errorf("whiteboard list after folder delete = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodGet, "/api/v1/tree?depth=5", ""); rec.Code != http.StatusOK ||
		strings.Contains(rec.Body.String(), `"path":"projects"`) {
		t.Errorf("tree after folder delete = %d, %s", rec.Code, rec.Body.String())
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
	if trashList.Total != 1 || len(trashList.Items) != 1 {
		t.Fatalf("trash list = %+v", trashList)
	}
	item := trashList.Items[0]
	if item.OriginalPath != "projects" || item.Kind != "folder" || item.ETag == "" {
		t.Fatalf("trash item = %+v", item)
	}
	restoreURL := "/api/v1/trash/" + url.PathEscape(item.Name) + "/restore"
	if rec := client.doRaw(http.MethodPost, restoreURL, "", map[string]string{"If-Match": `"stale"`}); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("restore with stale ETag = %d, want 412", rec.Code)
	}
	restored := client.doRaw(http.MethodPost, restoreURL, "", map[string]string{"If-Match": item.ETag})
	if restored.Code != http.StatusOK || !strings.Contains(restored.Body.String(), `"path":"projects"`) {
		t.Fatalf("restore folder = %d, %s", restored.Code, restored.Body.String())
	}
	if rec := client.do(http.MethodGet, "/api/v1/notes/by-path?path=projects/A.md", ""); rec.Code != http.StatusOK {
		t.Errorf("restored note = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodGet, "/api/v1/whiteboards", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), "projects/Board.excalidraw") {
		t.Errorf("restored whiteboard = %d, %s", rec.Code, rec.Body.String())
	}
	if rec := client.do(http.MethodGet, "/api/v1/trash", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"total":0`) {
		t.Errorf("trash after restore = %d, %s", rec.Code, rec.Body.String())
	}
}

func TestTrashRestoreConflictAndPurge(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	note := createNoteAPI(t, client, "inbox/One.md", "# One\n")
	if rec := client.doRaw(http.MethodDelete, "/api/v1/notes/"+note.ID, "", map[string]string{"If-Match": note.ETag}); rec.Code != http.StatusOK {
		t.Fatalf("delete note = %d, %s", rec.Code, rec.Body.String())
	}
	createNoteAPI(t, client, "inbox/One.md", "# Replacement\n")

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
	}
	if err := json.Unmarshal(trashRec.Body.Bytes(), &trashList); err != nil {
		t.Fatal(err)
	}
	if len(trashList.Items) != 1 || trashList.Items[0].OriginalPath != "inbox/One.md" || trashList.Items[0].Kind != "note" {
		t.Fatalf("trash items = %+v", trashList.Items)
	}
	item := trashList.Items[0]
	restoreURL := "/api/v1/trash/" + url.PathEscape(item.Name) + "/restore"
	if rec := client.doRaw(http.MethodPost, restoreURL, "", map[string]string{"If-Match": item.ETag}); rec.Code != http.StatusConflict ||
		!strings.Contains(rec.Body.String(), "path_exists") {
		t.Fatalf("restore over existing path = %d, %s", rec.Code, rec.Body.String())
	}

	purgeURL := "/api/v1/trash/" + url.PathEscape(item.Name)
	if rec := client.doRaw(http.MethodDelete, purgeURL, "", map[string]string{"If-Match": `"stale"`}); rec.Code != http.StatusPreconditionFailed {
		t.Errorf("purge with stale ETag = %d, want 412", rec.Code)
	}
	purged := client.doRaw(http.MethodDelete, purgeURL, "", map[string]string{"If-Match": item.ETag})
	if purged.Code != http.StatusOK || !strings.Contains(purged.Body.String(), `"purged":true`) {
		t.Fatalf("purge = %d, %s", purged.Code, purged.Body.String())
	}
	if rec := client.do(http.MethodGet, "/api/v1/trash", ""); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"total":0`) {
		t.Errorf("trash after purge = %d, %s", rec.Code, rec.Body.String())
	}

	second := createNoteAPI(t, client, "inbox/Two.md", "# Two\n")
	if rec := client.doRaw(http.MethodDelete, "/api/v1/notes/"+second.ID, "", map[string]string{"If-Match": second.ETag}); rec.Code != http.StatusOK {
		t.Fatalf("delete second note = %d, %s", rec.Code, rec.Body.String())
	}
	trashRec = client.do(http.MethodGet, "/api/v1/trash", "")
	if err := json.Unmarshal(trashRec.Body.Bytes(), &trashList); err != nil {
		t.Fatal(err)
	}
	if len(trashList.Items) != 1 {
		t.Fatalf("trash items before explicit restore = %+v", trashList.Items)
	}
	item = trashList.Items[0]
	restoreURL = "/api/v1/trash/" + url.PathEscape(item.Name) + "/restore"
	restored := client.doRaw(http.MethodPost, restoreURL, `{"path":"inbox/Restored.md"}`, map[string]string{"If-Match": item.ETag})
	if restored.Code != http.StatusOK || !strings.Contains(restored.Body.String(), `"path":"inbox/Restored.md"`) {
		t.Fatalf("explicit restore = %d, %s", restored.Code, restored.Body.String())
	}
	if rec := client.do(http.MethodGet, "/api/v1/notes/by-path?path=inbox/Restored.md", ""); rec.Code != http.StatusOK {
		t.Errorf("restored note by path = %d, %s", rec.Code, rec.Body.String())
	}
}
