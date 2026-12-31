package client

import (
	"context"
	"net/http"
	"net/url"
)

// TodoFields is the parsed todo.txt line metadata.
type TodoFields struct {
	Completed      bool              `json:"completed"`
	Priority       string            `json:"priority,omitempty"`
	CreationDate   string            `json:"creation_date,omitempty"`
	CompletionDate string            `json:"completion_date,omitempty"`
	Description    string            `json:"description"`
	Projects       []string          `json:"projects"`
	Contexts       []string          `json:"contexts"`
	Due            string            `json:"due,omitempty"`
	Metadata       map[string]string `json:"metadata,omitempty"`
}

// ProjectLink is a +project token resolved against project notes.
type ProjectLink struct {
	Key        string `json:"key"`
	ID         string `json:"id,omitempty"`
	Path       string `json:"path,omitempty"`
	Title      string `json:"title,omitempty"`
	Resolution string `json:"resolution"`
}

// NoteLink is a note:<ref> metadata token resolved against notes.
type NoteLink struct {
	Ref        string `json:"ref"`
	ID         string `json:"id,omitempty"`
	Path       string `json:"path,omitempty"`
	Title      string `json:"title,omitempty"`
	Resolution string `json:"resolution"`
}

// TodoLinks are the resolved relationships carried by a todo line.
type TodoLinks struct {
	Projects []ProjectLink `json:"projects,omitempty"`
	Note     *NoteLink     `json:"note,omitempty"`
}

// TodoItem is one addressed todo.txt line.
type TodoItem struct {
	Path     string     `json:"path"`
	Line     int        `json:"line"`
	LineHash string     `json:"line_hash"`
	Raw      string     `json:"raw"`
	Fields   TodoFields `json:"fields"`
	Links    *TodoLinks `json:"links,omitempty"`
}

// TodoList mirrors GET /api/v1/todos.
type TodoList struct {
	Todos []TodoItem `json:"todos"`
	Total int        `json:"total"`
}

// TodoResult is returned by POST/PATCH /api/v1/todos.
type TodoResult struct {
	Todo TodoItem `json:"todo"`
	ETag string   `json:"etag"`
}

// TodoFilter narrows a todo list request.
type TodoFilter struct {
	Status    string
	Project   string
	Context   string
	Priority  string
	DueBefore string
	File      string
	Query     string
}

// AddTodoInput is the body of POST /api/v1/todos.
type AddTodoInput struct {
	File  string `json:"file"`
	Line  int    `json:"line,omitempty"`
	Text  string `json:"text"`
	Above bool   `json:"above,omitempty"`
}

// TodoSet holds one PATCH's set fields.
type TodoSet struct {
	Completed   *bool   `json:"completed,omitempty"`
	Priority    *string `json:"priority,omitempty"`
	Due         *string `json:"due,omitempty"`
	Description *string `json:"description,omitempty"`
	Note        *string `json:"note,omitempty"`
}

// PatchTodoInput is the body of PATCH /api/v1/todos.
type PatchTodoInput struct {
	File        string   `json:"file"`
	Line        int      `json:"line"`
	LineHash    string   `json:"line_hash,omitempty"`
	Set         *TodoSet `json:"set,omitempty"`
	AddProjects []string `json:"add_projects,omitempty"`
	RmProjects  []string `json:"rm_projects,omitempty"`
	AddContexts []string `json:"add_contexts,omitempty"`
	RmContexts  []string `json:"rm_contexts,omitempty"`
}

// MoveTodoInput is the body of POST /api/v1/todos/move.
type MoveTodoInput struct {
	File     string `json:"file"`
	Line     int    `json:"line"`
	LineHash string `json:"line_hash,omitempty"`
	ToFile   string `json:"to_file"`
	ToETag   string `json:"to_etag,omitempty"`
}

// TodoMoveResult is returned by POST /api/v1/todos/move.
type TodoMoveResult struct {
	Moved bool     `json:"moved"`
	From  string   `json:"from"`
	To    string   `json:"to"`
	Todo  TodoItem `json:"todo"`
	ETag  string   `json:"etag"`
}

// TodoCount is one project or context with its line count.
type TodoCount struct {
	Name  string    `json:"name"`
	Count int       `json:"count"`
	Note  *NoteLink `json:"note,omitempty"`
}

// ProjectSummary is a project note with open and done todo counts.
type ProjectSummary struct {
	Key   string `json:"key"`
	ID    string `json:"id,omitempty"`
	Path  string `json:"path,omitempty"`
	Title string `json:"title,omitempty"`
	Open  int    `json:"open"`
	Done  int    `json:"done"`
}

// ListTodos returns todo lines matching the filter.
func (c *Client) ListTodos(ctx context.Context, filter TodoFilter) (TodoList, error) {
	query := url.Values{}
	if filter.Status != "" {
		query.Set("status", filter.Status)
	}
	if filter.Project != "" {
		query.Set("project", filter.Project)
	}
	if filter.Context != "" {
		query.Set("context", filter.Context)
	}
	if filter.Priority != "" {
		query.Set("priority", filter.Priority)
	}
	if filter.DueBefore != "" {
		query.Set("due_before", filter.DueBefore)
	}
	if filter.File != "" {
		query.Set("file", filter.File)
	}
	if filter.Query != "" {
		query.Set("q", filter.Query)
	}
	var out TodoList
	err := c.do(ctx, http.MethodGet, withQuery("/api/v1/todos", query), nil, &out, nil)
	return out, err
}

// AddTodo appends or inserts a todo line.
func (c *Client) AddTodo(ctx context.Context, in AddTodoInput, etag string) (TodoResult, error) {
	headers := http.Header{}
	if etag != "" {
		headers.Set("If-Match", etag)
	}
	var out TodoResult
	err := c.do(ctx, http.MethodPost, "/api/v1/todos", in, &out, headers)
	return out, err
}

// PatchTodo edits one todo line in place.
func (c *Client) PatchTodo(ctx context.Context, in PatchTodoInput, etag string) (TodoResult, error) {
	headers := http.Header{}
	if etag != "" {
		headers.Set("If-Match", etag)
	}
	var out TodoResult
	err := c.do(ctx, http.MethodPatch, "/api/v1/todos", in, &out, headers)
	return out, err
}

// MoveTodo moves one todo line to another todo file.
func (c *Client) MoveTodo(ctx context.Context, in MoveTodoInput, etag string) (TodoMoveResult, error) {
	headers := http.Header{}
	if etag != "" {
		headers.Set("If-Match", etag)
	}
	var out TodoMoveResult
	err := c.do(ctx, http.MethodPost, "/api/v1/todos/move", in, &out, headers)
	return out, err
}

// TodoProjects returns distinct projects with counts.
func (c *Client) TodoProjects(ctx context.Context) ([]TodoCount, error) {
	var out struct {
		Projects []TodoCount `json:"projects"`
	}
	err := c.do(ctx, http.MethodGet, "/api/v1/todos/projects", nil, &out, nil)
	return out.Projects, err
}

// TodoContexts returns distinct contexts with counts.
func (c *Client) TodoContexts(ctx context.Context) ([]TodoCount, error) {
	var out struct {
		Contexts []TodoCount `json:"contexts"`
	}
	err := c.do(ctx, http.MethodGet, "/api/v1/todos/contexts", nil, &out, nil)
	return out.Contexts, err
}

// ListProjects returns project notes with todo counts.
func (c *Client) ListProjects(ctx context.Context) ([]ProjectSummary, error) {
	var out struct {
		Projects []ProjectSummary `json:"projects"`
	}
	err := c.do(ctx, http.MethodGet, "/api/v1/projects", nil, &out, nil)
	return out.Projects, err
}
