package api

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/caleblewallen/lewnotes/server/internal/boards"
)

func boardsAvailable(w http.ResponseWriter, r *http.Request, opts Options) bool {
	if opts.Boards == nil {
		writeProblem(w, r, http.StatusServiceUnavailable, "whiteboards_unavailable", "The whiteboard service is not available.")
		return false
	}
	return true
}

func rejectBoardQuery(w http.ResponseWriter, r *http.Request) bool {
	for key := range r.URL.Query() {
		writeProblem(w, r, http.StatusBadRequest, "unknown_query_parameter",
			"Unknown query parameter: "+key)
		return true
	}
	return false
}

func writeBoardScene(w http.ResponseWriter, status int, data []byte, etag string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeBoardError(w http.ResponseWriter, r *http.Request, opts Options, err error) {
	var conflict *boards.ConflictError
	switch {
	case errors.Is(err, boards.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "whiteboard_not_found", "No whiteboard exists at that path.")
	case errors.Is(err, boards.ErrExists):
		writeProblem(w, r, http.StatusConflict, "whiteboard_exists", "A whiteboard already exists at that path.")
	case errors.Is(err, boards.ErrInvalidPath):
		writeProblem(w, r, http.StatusBadRequest, "invalid_path", err.Error())
	case errors.Is(err, boards.ErrInvalidBoard):
		writeProblem(w, r, http.StatusBadRequest, "invalid_whiteboard", err.Error())
	case errors.Is(err, boards.ErrBoardTooLarge):
		writeProblem(w, r, http.StatusRequestEntityTooLarge, "whiteboard_too_large", "The whiteboard exceeds the size limit.")
	case errors.Is(err, boards.ErrPreconditionRequired):
		writeProblem(w, r, http.StatusPreconditionRequired, "if_match_required",
			"Send If-Match with the whiteboard's current ETag.")
	case errors.As(err, &conflict):
		w.Header().Set("ETag", conflict.ETag)
		writeProblem(w, r, http.StatusPreconditionFailed, "etag_mismatch",
			"The whiteboard changed since your ETag. Refetch it and retry.")
	default:
		opts.Logger.Error("whiteboard request failed", "error", err, "path", r.URL.Path)
		writeProblem(w, r, http.StatusInternalServerError, "whiteboard_failed", "The whiteboard operation failed.")
	}
}

func handleListWhiteboards(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !boardsAvailable(w, r, opts) || rejectBoardQuery(w, r) {
			return
		}
		result, err := opts.Boards.List(r.Context())
		if err != nil {
			writeBoardError(w, r, opts, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func handleCreateWhiteboard(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !boardsAvailable(w, r, opts) || rejectBoardQuery(w, r) {
			return
		}
		var req struct {
			Path string `json:"path"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Path) == "" {
			writeProblem(w, r, http.StatusBadRequest, "invalid_body",
				`Request body must be JSON like {"path":"whiteboards/Diagram"}.`)
			return
		}
		summary, err := opts.Boards.Create(withOrigin(r).Context(), req.Path)
		if err != nil {
			writeBoardError(w, r, opts, err)
			return
		}
		w.Header().Set("Location", "/api/v1/whiteboards/"+escapePath(summary.Path))
		w.Header().Set("ETag", summary.ETag)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusCreated, summary)
	}
}

func handleMoveWhiteboard(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !boardsAvailable(w, r, opts) || rejectBoardQuery(w, r) {
			return
		}
		var req struct {
			Path         string `json:"path"`
			NewPath      string `json:"new_path"`
			RewriteLinks *bool  `json:"rewrite_links"`
		}
		if err := decodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Path) == "" || strings.TrimSpace(req.NewPath) == "" {
			writeProblem(w, r, http.StatusBadRequest, "invalid_body",
				`Request body must be JSON like {"path":"whiteboards/Old.excalidraw","new_path":"whiteboards/New.excalidraw"}.`)
			return
		}
		rewrite := true
		if req.RewriteLinks != nil {
			rewrite = *req.RewriteLinks
		}
		result, err := opts.Boards.Move(withOrigin(r).Context(), req.Path, req.NewPath, rewrite)
		if err != nil {
			writeBoardError(w, r, opts, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func handleGetWhiteboard(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !boardsAvailable(w, r, opts) || rejectBoardQuery(w, r) {
			return
		}
		data, etag, err := opts.Boards.Read(r.Context(), r.PathValue("path"))
		if err != nil {
			writeBoardError(w, r, opts, err)
			return
		}
		if matchesETag(r.Header.Get("If-None-Match"), etag) {
			w.Header().Set("ETag", etag)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		writeBoardScene(w, http.StatusOK, data, etag)
	}
}

func handleUpdateWhiteboard(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !boardsAvailable(w, r, opts) || rejectBoardQuery(w, r) {
			return
		}
		body := http.MaxBytesReader(w, r.Body, opts.Boards.MaxBytes()+1)
		data, err := io.ReadAll(body)
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeProblem(w, r, http.StatusRequestEntityTooLarge, "whiteboard_too_large",
					"The whiteboard exceeds the size limit.")
			} else {
				writeProblem(w, r, http.StatusBadRequest, "invalid_body", "Could not read the whiteboard scene.")
			}
			return
		}
		summary, err := opts.Boards.Update(withOrigin(r).Context(), r.PathValue("path"), data, r.Header.Get("If-Match"))
		if err != nil {
			writeBoardError(w, r, opts, err)
			return
		}
		writeBoardScene(w, http.StatusOK, data, summary.ETag)
	}
}

func handleDeleteWhiteboard(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !boardsAvailable(w, r, opts) || rejectBoardQuery(w, r) {
			return
		}
		result, err := opts.Boards.Delete(withOrigin(r).Context(), r.PathValue("path"), r.Header.Get("If-Match"))
		if err != nil {
			writeBoardError(w, r, opts, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, result)
	}
}

func escapePath(rel string) string {
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	return strings.Join(parts, "/")
}
