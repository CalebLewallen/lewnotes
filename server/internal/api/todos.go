package api

import (
	"errors"
	"net/http"

	"github.com/caleblewallen/lewnotes/server/internal/notes"
	"github.com/caleblewallen/lewnotes/server/internal/todos"
)

func todosAvailable(w http.ResponseWriter, r *http.Request, opts Options) bool {
	if opts.Todos == nil {
		writeProblem(w, r, http.StatusServiceUnavailable, "todos_unavailable", "The todo service is not available.")
		return false
	}
	return true
}

func writeTodoResult(w http.ResponseWriter, status int, item todos.Item, etag string) {
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, status, map[string]any{"todo": item, "etag": etag})
}

func writeTodoError(w http.ResponseWriter, r *http.Request, opts Options, err error) {
	var lineConflict *todos.LineConflictError
	var noteConflict *notes.ConflictError
	switch {
	case errors.Is(err, todos.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "todo_file_not_found", "No todo file matches that path.")
	case errors.Is(err, todos.ErrLineNotFound):
		writeProblem(w, r, http.StatusNotFound, "todo_line_not_found", "No todo line exists at that line number.")
	case errors.Is(err, todos.ErrInvalidFile):
		writeProblem(w, r, http.StatusBadRequest, "invalid_todo_file", err.Error())
	case errors.Is(err, todos.ErrInvalidQuery):
		writeProblem(w, r, http.StatusBadRequest, "invalid_query", err.Error())
	case errors.Is(err, todos.ErrInvalidTodo):
		writeProblem(w, r, http.StatusBadRequest, "invalid_todo", err.Error())
	case errors.As(err, &lineConflict):
		writeProblem(w, r, http.StatusConflict, "todo_line_conflict", err.Error())
	case errors.Is(err, notes.ErrPreconditionRequired):
		writeProblem(w, r, http.StatusPreconditionRequired, "if_match_required",
			"Send If-Match with the todo file's current ETag.")
	case errors.As(err, &noteConflict):
		w.Header().Set("ETag", noteConflict.ETag)
		writeProblem(w, r, http.StatusPreconditionFailed, "etag_mismatch",
			"The todo file changed since your ETag. Refetch it and retry.")
	default:
		opts.Logger.Error("todo request failed", "error", err, "path", r.URL.Path)
		writeProblem(w, r, http.StatusInternalServerError, "todo_failed", "The todo operation failed.")
	}
}

func handleListTodos(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !todosAvailable(w, r, opts) {
			return
		}
		query := r.URL.Query()
		allowed := map[string]bool{
			"status": true, "project": true, "context": true, "priority": true,
			"due_before": true, "file": true, "q": true,
		}
		for key := range query {
			if !allowed[key] {
				writeProblem(w, r, http.StatusBadRequest, "unknown_query_parameter",
					"Unknown query parameter: "+key)
				return
			}
		}
		result, err := opts.Todos.List(r.Context(), todos.ListFilter{
			Status:    query.Get("status"),
			Project:   query.Get("project"),
			Context:   query.Get("context"),
			Priority:  query.Get("priority"),
			DueBefore: query.Get("due_before"),
			File:      query.Get("file"),
			Query:     query.Get("q"),
		})
		if err != nil {
			writeTodoError(w, r, opts, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func handleAddTodo(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !todosAvailable(w, r, opts) {
			return
		}
		var req todos.AddInput
		if err := decodeJSON(w, r, &req); err != nil {
			writeProblem(w, r, http.StatusBadRequest, "invalid_body",
				`Request body must be JSON like {"file":"todo.md","text":"Call plumber +home"}.`)
			return
		}
		item, etag, err := opts.Todos.Add(withOrigin(r).Context(), req, r.Header.Get("If-Match"))
		if err != nil {
			writeTodoError(w, r, opts, err)
			return
		}
		writeTodoResult(w, http.StatusCreated, item, etag)
	}
}

func handlePatchTodo(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !todosAvailable(w, r, opts) {
			return
		}
		var req todos.PatchInput
		if err := decodeJSON(w, r, &req); err != nil {
			writeProblem(w, r, http.StatusBadRequest, "invalid_body",
				`Request body must be JSON like {"file":"todo.md","line":4,"line_hash":"...","set":{"completed":true}}.`)
			return
		}
		item, etag, err := opts.Todos.Patch(withOrigin(r).Context(), req, r.Header.Get("If-Match"))
		if err != nil {
			writeTodoError(w, r, opts, err)
			return
		}
		writeTodoResult(w, http.StatusOK, item, etag)
	}
}

func handleMoveTodo(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !todosAvailable(w, r, opts) {
			return
		}
		var req todos.MoveInput
		if err := decodeJSON(w, r, &req); err != nil {
			writeProblem(w, r, http.StatusBadRequest, "invalid_body",
				`Request body must be JSON like {"file":"todo.md","line":4,"line_hash":"...","to_file":"todos/garden.md"}.`)
			return
		}
		result, err := opts.Todos.Move(withOrigin(r).Context(), req, r.Header.Get("If-Match"))
		if err != nil {
			writeTodoError(w, r, opts, err)
			return
		}
		w.Header().Set("ETag", result.ETag)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, result)
	}
}

func handleProjects(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !todosAvailable(w, r, opts) {
			return
		}
		projects, err := opts.Todos.ProjectList(r.Context())
		if err != nil {
			writeTodoError(w, r, opts, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"projects": projects})
	}
}

func handleTodoProjects(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !todosAvailable(w, r, opts) {
			return
		}
		projects, err := opts.Todos.Projects(r.Context())
		if err != nil {
			writeTodoError(w, r, opts, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"projects": projects})
	}
}

func handleTodoContexts(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !todosAvailable(w, r, opts) {
			return
		}
		contexts, err := opts.Todos.Contexts(r.Context())
		if err != nil {
			writeTodoError(w, r, opts, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"contexts": contexts})
	}
}
