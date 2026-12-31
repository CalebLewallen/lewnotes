package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/caleblewallen/lewnotes/server/internal/attachments"
)

func attachmentsAvailable(w http.ResponseWriter, r *http.Request, opts Options) bool {
	if opts.Attachments == nil {
		writeProblem(w, r, http.StatusServiceUnavailable, "attachments_unavailable", "The attachment service is not available.")
		return false
	}
	return true
}

func writeAttachmentError(w http.ResponseWriter, r *http.Request, opts Options, err error) {
	var conflict *attachments.ConflictError
	switch {
	case errors.Is(err, attachments.ErrNotFound):
		writeProblem(w, r, http.StatusNotFound, "attachment_not_found", "No attachment exists at that path.")
	case errors.Is(err, attachments.ErrInvalidPath), errors.Is(err, attachments.ErrInvalidName):
		writeProblem(w, r, http.StatusBadRequest, "invalid_attachment", err.Error())
	case errors.Is(err, attachments.ErrPreconditionRequired):
		writeProblem(w, r, http.StatusPreconditionRequired, "if_match_required",
			"Send If-Match with the attachment's current ETag.")
	case errors.As(err, &conflict):
		w.Header().Set("ETag", conflict.ETag)
		writeProblem(w, r, http.StatusPreconditionFailed, "etag_mismatch",
			"The attachment changed since your ETag. Refetch it and retry.")
	default:
		opts.Logger.Error("attachment request failed", "error", err, "path", r.URL.Path)
		writeProblem(w, r, http.StatusInternalServerError, "attachment_failed", "The attachment operation failed.")
	}
}

func handleUploadAttachment(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !attachmentsAvailable(w, r, opts) {
			return
		}
		maxBody := opts.Attachments.MaxBytes() + (1 << 20)
		r.Body = http.MaxBytesReader(w, r.Body, maxBody)
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			var maxErr *http.MaxBytesError
			switch {
			case errors.As(err, &maxErr):
				writeProblem(w, r, http.StatusRequestEntityTooLarge, "attachment_too_large",
					"The upload exceeds the configured attachments.max_size_mb limit.")
			default:
				writeProblem(w, r, http.StatusBadRequest, "invalid_multipart",
					"Send multipart/form-data with a file field and optional folder field.")
			}
			return
		}
		if r.MultipartForm != nil {
			defer r.MultipartForm.RemoveAll()
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			writeProblem(w, r, http.StatusBadRequest, "missing_file",
				"The multipart form must include a file field.")
			return
		}
		defer file.Close()

		result, err := opts.Attachments.Upload(withOrigin(r).Context(), file, header.Filename, r.FormValue("folder"))
		if err != nil {
			switch {
			case errors.Is(err, attachments.ErrTooLarge):
				writeProblem(w, r, http.StatusRequestEntityTooLarge, "attachment_too_large",
					"The upload exceeds the configured attachments.max_size_mb limit.")
			case errors.Is(err, attachments.ErrUnsupportedMIME):
				writeProblem(w, r, http.StatusUnsupportedMediaType, "unsupported_media_type", err.Error())
			case errors.Is(err, attachments.ErrInvalidName):
				writeProblem(w, r, http.StatusBadRequest, "invalid_attachment", err.Error())
			default:
				opts.Logger.Error("attachment upload failed", "error", err, "path", r.URL.Path)
				writeProblem(w, r, http.StatusInternalServerError, "attachment_failed", "The upload failed.")
			}
			return
		}
		w.Header().Set("Location", "/api/v1/files/"+result.Path)
		writeJSON(w, http.StatusCreated, result)
	}
}

func handleListAttachments(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !attachmentsAvailable(w, r, opts) {
			return
		}
		query := r.URL.Query()
		for key := range query {
			if key != "orphaned" {
				writeProblem(w, r, http.StatusBadRequest, "unknown_query_parameter",
					"Unknown query parameter: "+key)
				return
			}
		}
		var orphaned *bool
		if raw := query.Get("orphaned"); raw != "" {
			value, err := strconv.ParseBool(raw)
			if err != nil {
				writeProblem(w, r, http.StatusBadRequest, "invalid_orphaned",
					"orphaned must be true or false.")
				return
			}
			orphaned = &value
		}
		result, err := opts.Attachments.List(r.Context(), orphaned)
		if err != nil {
			opts.Logger.Error("list attachments failed", "error", err)
			writeProblem(w, r, http.StatusInternalServerError, "attachments_failed", "Could not list attachments.")
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func handleGetAttachment(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !attachmentsAvailable(w, r, opts) {
			return
		}
		info, err := opts.Attachments.Info(r.Context(), r.PathValue("path"))
		if err != nil {
			writeAttachmentError(w, r, opts, err)
			return
		}
		w.Header().Set("ETag", info.ETag)
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, info)
	}
}

func handleDeleteAttachment(opts Options) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !attachmentsAvailable(w, r, opts) {
			return
		}
		result, err := opts.Attachments.Delete(withOrigin(r).Context(), r.PathValue("path"), r.Header.Get("If-Match"))
		if err != nil {
			writeAttachmentError(w, r, opts, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, result)
	}
}
