package client

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAttachmentInfoAndDeleteUseEncodedPathAndIfMatch(t *testing.T) {
	var gotInfoMethod, gotInfoPath string
	var gotDeleteMethod, gotDeletePath, gotIfMatch string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodGet:
			gotInfoMethod, gotInfoPath = r.Method, r.URL.EscapedPath()
			_ = json.NewEncoder(w).Encode(AttachmentInfo{
				Path: "attachments/Kitchen Sketch.png", ETag: `"img-1"`,
			})
		case http.MethodDelete:
			gotDeleteMethod, gotDeletePath, gotIfMatch = r.Method, r.URL.EscapedPath(), r.Header.Get("If-Match")
			if gotIfMatch != `"img-1"` {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusPreconditionFailed)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"type": "etag_mismatch", "title": "Precondition Failed", "status": 412, "detail": "stale",
				})
				return
			}
			_ = json.NewEncoder(w).Encode(AttachmentDeleteResult{
				Deleted: true, Path: "attachments/Kitchen Sketch.png",
				TrashPath: ".lewnotes/trash/attachments/Kitchen Sketch.png",
			})
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer srv.Close()

	c := New(srv.URL)
	c.Token = "token"
	info, err := c.AttachmentInfo(context.Background(), "attachments/Kitchen Sketch.png")
	if err != nil {
		t.Fatalf("AttachmentInfo() error = %v", err)
	}
	if info.Path != "attachments/Kitchen Sketch.png" || info.ETag != `"img-1"` {
		t.Fatalf("info = %+v", info)
	}
	if gotInfoMethod != http.MethodGet || gotInfoPath != "/api/v1/attachments/attachments/Kitchen%20Sketch.png" {
		t.Fatalf("GET request = %s %s", gotInfoMethod, gotInfoPath)
	}

	result, err := c.DeleteAttachment(context.Background(), "attachments/Kitchen Sketch.png", info.ETag)
	if err != nil {
		t.Fatalf("DeleteAttachment() error = %v", err)
	}
	if gotDeleteMethod != http.MethodDelete || gotDeletePath != "/api/v1/attachments/attachments/Kitchen%20Sketch.png" || gotIfMatch != `"img-1"` {
		t.Fatalf("DELETE request = %s %s if-match=%q", gotDeleteMethod, gotDeletePath, gotIfMatch)
	}
	if !result.Deleted || result.Path != info.Path || result.TrashPath != ".lewnotes/trash/"+info.Path {
		t.Fatalf("delete result = %+v", result)
	}

	if _, err := c.DeleteAttachment(context.Background(), "attachments/Kitchen Sketch.png", `"stale"`); err == nil {
		t.Fatal("stale DeleteAttachment() error = nil, want conflict")
	}
}
