package index

import (
	"context"
	"testing"
)

func TestSearchWhiteboards(t *testing.T) {
	ctx := context.Background()
	ix := testIndex(t)
	rows := []WhiteboardRow{
		{Path: "inbox/Kitchen Plan.excalidraw", ContentHash: "hash-1"},
		{Path: "inbox/Garden.excalidraw", ContentHash: "hash-2"},
		{Path: "whiteboards/HTML <Plan>.excalidraw", ContentHash: "hash-3"},
	}
	for _, row := range rows {
		if err := ix.UpsertWhiteboard(ctx, row); err != nil {
			t.Fatalf("UpsertWhiteboard(%s) error = %v", row.Path, err)
		}
	}

	hits, total, err := ix.SearchWhiteboards(ctx, WhiteboardSearchFilter{Terms: []string{"KITCHEN"}})
	if err != nil || total != 1 || len(hits) != 1 {
		t.Fatalf("kitchen search = %+v, total %d, err %v", hits, total, err)
	}
	hit := hits[0]
	if hit.Type != "whiteboard" || hit.Path != "inbox/Kitchen Plan.excalidraw" ||
		hit.Title != "Kitchen Plan" || hit.ID != "" || hit.Tags == nil ||
		hit.Snippet != "inbox/<mark>Kitchen</mark> Plan.excalidraw" {
		t.Fatalf("kitchen hit = %+v", hit)
	}

	hits, total, err = ix.SearchWhiteboards(ctx, WhiteboardSearchFilter{
		Terms:      []string{"plan"},
		NegTerms:   []string{"garden"},
		PathPrefix: "inbox/",
	})
	if err != nil || total != 1 || len(hits) != 1 || hits[0].Title != "Kitchen Plan" {
		t.Fatalf("filtered search = %+v, total %d, err %v", hits, total, err)
	}

	hits, total, err = ix.SearchWhiteboards(ctx, WhiteboardSearchFilter{
		Terms:  []string{"plan"},
		Limit:  1,
		Offset: 1,
	})
	if err != nil || total != 2 || len(hits) != 1 || hits[0].Path != "whiteboards/HTML <Plan>.excalidraw" {
		t.Fatalf("paged search = %+v, total %d, err %v", hits, total, err)
	}
	if got := hits[0].Snippet; got != "whiteboards/HTML &lt;<mark>Plan</mark>&gt;.excalidraw" {
		t.Fatalf("escaped snippet = %q", got)
	}

	hits, total, err = ix.SearchWhiteboards(ctx, WhiteboardSearchFilter{Terms: []string{"%_"}})
	if err != nil || total != 0 || len(hits) != 0 {
		t.Fatalf("wildcard search = %+v, total %d, err %v", hits, total, err)
	}

	if err := ix.DeleteWhiteboard(ctx, "inbox/Garden.excalidraw"); err != nil {
		t.Fatal(err)
	}
	if _, total, err := ix.SearchWhiteboards(ctx, WhiteboardSearchFilter{}); err != nil || total != 2 {
		t.Fatalf("after delete total = %d, err %v; want 2", total, err)
	}
}
