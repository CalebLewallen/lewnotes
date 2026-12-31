package client

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
)

// Attachment is the result of POST /api/v1/attachments.
type Attachment struct {
	Path     string `json:"path"`
	Markdown string `json:"markdown"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	MIME     string `json:"mime"`
}

// AttachmentSummary is one row of GET /api/v1/attachments.
type AttachmentSummary struct {
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
	Size     int64  `json:"size"`
	MIME     string `json:"mime"`
	Orphaned bool   `json:"orphaned"`
}

// AttachmentList mirrors GET /api/v1/attachments.
type AttachmentList struct {
	Attachments []AttachmentSummary `json:"attachments"`
	Total       int                 `json:"total"`
}

// AttachmentInfo mirrors GET /api/v1/attachments/{path}.
type AttachmentInfo struct {
	Path string `json:"path"`
	ETag string `json:"etag"`
}

// AttachmentDeleteResult mirrors DELETE /api/v1/attachments/{path}.
type AttachmentDeleteResult struct {
	Deleted   bool     `json:"deleted"`
	Path      string   `json:"path"`
	TrashPath string   `json:"trash_path"`
	Warnings  []string `json:"warnings,omitempty"`
}

// UploadAttachment posts a multipart file and optional folder under the
// attachments root.
func (c *Client) UploadAttachment(ctx context.Context, r io.Reader, filename, folder string) (Attachment, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if folder != "" {
		if err := writer.WriteField("folder", folder); err != nil {
			return Attachment{}, fmt.Errorf("encode folder: %w", err)
		}
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		return Attachment{}, fmt.Errorf("encode file field: %w", err)
	}
	if _, err := io.Copy(part, r); err != nil {
		return Attachment{}, fmt.Errorf("read file: %w", err)
	}
	if err := writer.Close(); err != nil {
		return Attachment{}, fmt.Errorf("finish multipart body: %w", err)
	}
	var out Attachment
	err = c.doRequest(ctx, http.MethodPost, "/api/v1/attachments", &buf, writer.FormDataContentType(), &out, nil)
	return out, err
}

// ListAttachments lists attachments, optionally filtered by orphan state.
func (c *Client) ListAttachments(ctx context.Context, orphaned *bool) (AttachmentList, error) {
	query := url.Values{}
	if orphaned != nil {
		query.Set("orphaned", strconv.FormatBool(*orphaned))
	}
	var out AttachmentList
	err := c.do(ctx, http.MethodGet, withQuery("/api/v1/attachments", query), nil, &out, nil)
	return out, err
}

// AttachmentInfo returns an attachment's current path and ETag.
func (c *Client) AttachmentInfo(ctx context.Context, path string) (AttachmentInfo, error) {
	var out AttachmentInfo
	err := c.do(ctx, http.MethodGet, "/api/v1/attachments/"+escapeVaultPath(path), nil, &out, nil)
	return out, err
}

// DeleteAttachment soft-deletes an attachment, requiring the current ETag.
func (c *Client) DeleteAttachment(ctx context.Context, path, etag string) (AttachmentDeleteResult, error) {
	headers := http.Header{"If-Match": {etag}}
	var out AttachmentDeleteResult
	err := c.do(ctx, http.MethodDelete, "/api/v1/attachments/"+escapeVaultPath(path), nil, &out, headers)
	return out, err
}
