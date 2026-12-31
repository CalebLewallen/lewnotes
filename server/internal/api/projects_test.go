package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestProjectsAndTodoLinksAPI(t *testing.T) {
	env := newTestEnv(t, 20)
	client := env.anon()
	client.setup(t)

	projectRec := client.do(http.MethodPost, "/api/v1/notes",
		`{"path":"inbox/Kitchen.md","content":"# Kitchen\n","frontmatter":{"project":"kitchen"}}`)
	if projectRec.Code != http.StatusCreated {
		t.Fatalf("create project note = %d, %s", projectRec.Code, projectRec.Body.String())
	}
	project := createNoteAPI(t, client, "inbox/Sink.md", "# Sink details\n")

	add := client.do(http.MethodPost, "/api/v1/todos",
		`{"file":"todo.md","text":`+mustJSON(t, "Fix sink +kitchen note:"+project.ID)+`}`)
	if add.Code != http.StatusCreated {
		t.Fatalf("add todo = %d, %s", add.Code, add.Body.String())
	}
	var added struct {
		Todo struct {
			Line     int    `json:"line"`
			LineHash string `json:"line_hash"`
			Raw      string `json:"raw"`
			Links    struct {
				Projects []struct {
					Key        string `json:"key"`
					ID         string `json:"id"`
					Path       string `json:"path"`
					Resolution string `json:"resolution"`
				} `json:"projects"`
				Note *struct {
					Ref        string `json:"ref"`
					ID         string `json:"id"`
					Path       string `json:"path"`
					Resolution string `json:"resolution"`
				} `json:"note"`
			} `json:"links"`
		} `json:"todo"`
		ETag string `json:"etag"`
	}
	if err := json.Unmarshal(add.Body.Bytes(), &added); err != nil {
		t.Fatal(err)
	}
	if len(added.Todo.Links.Projects) != 1 || added.Todo.Links.Projects[0].Resolution != "resolved" ||
		added.Todo.Links.Projects[0].Path != "inbox/Kitchen.md" {
		t.Fatalf("project links = %+v", added.Todo.Links.Projects)
	}
	if added.Todo.Links.Note == nil || added.Todo.Links.Note.Resolution != "resolved" ||
		added.Todo.Links.Note.Path != "inbox/Sink.md" || added.Todo.Links.Note.ID != project.ID {
		t.Fatalf("note link = %+v", added.Todo.Links.Note)
	}

	projects := client.do(http.MethodGet, "/api/v1/projects", "")
	if projects.Code != http.StatusOK || !strings.Contains(projects.Body.String(), `"key":"kitchen"`) ||
		!strings.Contains(projects.Body.String(), `"open":1`) || !strings.Contains(projects.Body.String(), `"done":0`) {
		t.Fatalf("projects = %d, %s", projects.Code, projects.Body.String())
	}

	// Clearing set.note drops the note link while keeping +kitchen resolved.
	patch := client.doRaw(http.MethodPatch, "/api/v1/todos",
		`{"file":"todo.md","line":`+itoa(added.Todo.Line)+`,"line_hash":"`+added.Todo.LineHash+`","set":{"note":""}}`,
		map[string]string{"If-Match": added.ETag})
	if patch.Code != http.StatusOK || strings.Contains(patch.Body.String(), `"note":{`) {
		t.Fatalf("clear note = %d, %s", patch.Code, patch.Body.String())
	}
	if !strings.Contains(patch.Body.String(), `"key":"kitchen"`) {
		t.Errorf("clearing note dropped project link: %s", patch.Body.String())
	}
}
