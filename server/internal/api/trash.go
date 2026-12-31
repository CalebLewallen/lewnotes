package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/caleblewallen/lewnotes/server/internal/trash"
)

func trashAvailable(w http.ResponseWriter, r *http.Request, opts Options) bool {
	if opts.Trash == nil {
		writeProblem(w, r, http.StatusServiceUnavailable, "trash_unavailable", "The trash service is not available.")
		return false
	}
	return true
}

func writeTrashError(w http.ResponseWriter, r *http.Request, opts Options, err error) {
	var conflict *trash.ConflictError
	switch {
	case errors.Is(err, trash.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "trash_not_found", "No trash item matches that name.")
	case errors.Is(err, trash.ErrInvalidName):
		writeProblem(w, r, http.StatusBadRequest, "invalid_trash_name", "That is not a valid trash item name.")
	case errors.Is(err, trash.ErrInvalidPath), errors.Is(err, trash.ErrDestinationRequired):
		writeProblem(w, r, http.StatusBadRequest, "invalid_path", err.Error())
	case errors.Is(err, trash.ErrExists):
		writeProblem(w, r, http.StatusConflict, "path_exists", "A file or folder already exists at that path.")
	case errors.Is(err, trash.ErrPreconditionRequired):
		writeProblem(w, r, http.StatusPreconditionRequired, "if_match_required",
			"Send If-Match with the trash item's current ETag.")
	case errors.As(err, &conflict):
		w.Header().Set("ETag", conflict.ETag)
		writeProblem(w, r, http.StatusPreconditionFailed, "etag_mismatch",
			"The trash item changed since your ETag. Refetch it and retry.")
	default:
		opts.Logger.Error("trash request failed", "error", err, "path", r.URL.Path)
		writeProblem(w, r, http.StatusInternalServerError, "trash_failed", "The trash operation failed.")
	}
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); errors.Is(err, io.EOF) {
		return nil
	} else if err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("unexpected trailing data")
	}
	return nil
}

func handleListTrash(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !trashAvailable(w, r, opts) {
			return
		}
		result, err := opts.Trash.List(r.Context())
		if err != nil {
			writeTrashError(w, r, opts, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, result)
	}
}

func handleRestoreTrash(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !trashAvailable(w, r, opts) {
			return
		}
		var req struct {
			Path string `json:"path"`
		}
		if err := decodeOptionalJSON(w, r, &req); err != nil {
			writeProblem(w, r, http.StatusBadRequest, "invalid_body",
				`Request body must be JSON like {"path":"inbox/Kitchen.md"} or empty.`)
			return
		}
		result, err := opts.Trash.Restore(withOrigin(r).Context(), r.PathValue("name"), req.Path, r.Header.Get("If-Match"))
		if err != nil {
			writeTrashError(w, r, opts, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, result)
	}
}

func handlePurgeTrash(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !trashAvailable(w, r, opts) {
			return
		}
		result, err := opts.Trash.Purge(withOrigin(r).Context(), r.PathValue("name"), r.Header.Get("If-Match"))
		if err != nil {
			writeTrashError(w, r, opts, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, result)
	}
}
