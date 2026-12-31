package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// BoardSummary is one indexed whiteboard returned by GET /api/v1/whiteboards.
type BoardSummary struct {
	Path         string `json:"path"`
	ETag         string `json:"etag"`
	Size         int64  `json:"size"`
	ElementCount int    `json:"element_count"`
	HasFiles     bool   `json:"has_files"`
	UpdatedAt    string `json:"updated_at"`
}

// BoardList mirrors GET /api/v1/whiteboards.
type BoardList struct {
	Whiteboards []BoardSummary `json:"whiteboards"`
	Total       int            `json:"total"`
}

// Board is a raw Excalidraw scene with the path and ETag used to fetch it.
type Board struct {
	Path  string          `json:"path"`
	ETag  string          `json:"etag"`
	Scene json.RawMessage `json:"scene"`
}

// BoardMoveResult mirrors POST /api/v1/whiteboards/move.
type BoardMoveResult struct {
	Moved          bool         `json:"moved"`
	Whiteboard     BoardSummary `json:"whiteboard"`
	LinksRewritten int          `json:"links_rewritten"`
	Warnings       []string     `json:"warnings,omitempty"`
}

// BoardDeleteResult mirrors DELETE /api/v1/whiteboards/{path}.
type BoardDeleteResult struct {
	Deleted   bool   `json:"deleted"`
	TrashPath string `json:"trash_path"`
}

// ListWhiteboards returns every indexed whiteboard.
func (c *Client) ListWhiteboards(ctx context.Context) (BoardList, error) {
	var out BoardList
	err := c.do(ctx, http.MethodGet, "/api/v1/whiteboards", nil, &out, nil)
	return out, err
}

// CreateWhiteboard creates the canonical empty scene at path.
func (c *Client) CreateWhiteboard(ctx context.Context, path string) (BoardSummary, error) {
	var out BoardSummary
	err := c.do(ctx, http.MethodPost, "/api/v1/whiteboards", map[string]string{"path": path}, &out, nil)
	return out, err
}

// MoveWhiteboard renames or moves a whiteboard and optionally rewrites inbound embeds.
func (c *Client) MoveWhiteboard(ctx context.Context, path, newPath string, rewrite bool) (BoardMoveResult, error) {
	var out BoardMoveResult
	err := c.do(ctx, http.MethodPost, "/api/v1/whiteboards/move",
		map[string]any{"path": path, "new_path": newPath, "rewrite_links": rewrite}, &out, nil)
	return out, err
}

// GetWhiteboard fetches a scene by vault-relative path.
func (c *Client) GetWhiteboard(ctx context.Context, path string) (Board, error) {
	data, headers, err := c.doBytes(ctx, http.MethodGet, "/api/v1/whiteboards/"+escapeVaultPath(path), nil, nil)
	if err != nil {
		return Board{}, err
	}
	return Board{Path: strings.TrimPrefix(path, "/"), ETag: headers.Get("ETag"), Scene: json.RawMessage(data)}, nil
}

// UpdateWhiteboard replaces a scene, requiring the current ETag.
func (c *Client) UpdateWhiteboard(ctx context.Context, path string, scene []byte, etag string) (Board, error) {
	headersIn := http.Header{"If-Match": {etag}}
	data, headers, err := c.doBytes(ctx, http.MethodPut, "/api/v1/whiteboards/"+escapeVaultPath(path), scene, headersIn)
	if err != nil {
		return Board{}, err
	}
	sceneOut := json.RawMessage(data)
	if len(data) == 0 {
		sceneOut = json.RawMessage(scene)
	}
	return Board{Path: strings.TrimPrefix(path, "/"), ETag: headers.Get("ETag"), Scene: sceneOut}, nil
}

// DeleteWhiteboard soft-deletes a whiteboard, requiring the current ETag.
func (c *Client) DeleteWhiteboard(ctx context.Context, path, etag string) (BoardDeleteResult, error) {
	headersIn := http.Header{"If-Match": {etag}}
	var out BoardDeleteResult
	err := c.do(ctx, http.MethodDelete, "/api/v1/whiteboards/"+escapeVaultPath(path), nil, &out, headersIn)
	return out, err
}

func (c *Client) doBytes(ctx context.Context, method, path string, body []byte, headers http.Header) ([]byte, http.Header, error) {
	if c.BaseURL == "" {
		return nil, nil, fmt.Errorf("server URL is not configured")
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return nil, nil, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Lewnotes-Client", "cli")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	for key, values := range headers {
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %v", ErrUnreachable, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= http.StatusBadRequest {
		return nil, resp.Header, decodeProblem(resp)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, resp.Header, fmt.Errorf("read %s %s: %w", method, path, err)
	}
	return data, resp.Header, nil
}
