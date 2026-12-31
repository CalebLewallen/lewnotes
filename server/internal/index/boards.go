package index

import (
	"context"
	"fmt"
	"html"
	"path"
	"sort"
	"strings"
)

// WhiteboardRow is the indexed metadata for one .excalidraw file. Mtime is
// stored in Unix nanoseconds so quick same-size rewrites are not skipped.
type WhiteboardRow struct {
	Path         string
	ElementCount int
	ContentHash  string
	HasFiles     bool
	Size         int64
	Mtime        int64
}

// UpsertWhiteboard writes one whiteboard's metadata.
func (ix *Index) UpsertWhiteboard(ctx context.Context, row WhiteboardRow) error {
	hasFiles := 0
	if row.HasFiles {
		hasFiles = 1
	}
	_, err := ix.db.ExecContext(ctx, `
		INSERT INTO whiteboards (path, element_count, content_hash, has_files, size, mtime, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, unixepoch())
		ON CONFLICT(path) DO UPDATE SET
			element_count = excluded.element_count,
			content_hash = excluded.content_hash,
			has_files = excluded.has_files,
			size = excluded.size,
			mtime = excluded.mtime,
			updated_at = unixepoch()`,
		row.Path, row.ElementCount, row.ContentHash, hasFiles, row.Size, row.Mtime)
	if err != nil {
		return fmt.Errorf("upsert whiteboard %s: %w", row.Path, err)
	}
	return nil
}

// DeleteWhiteboard removes metadata for a whiteboard that is gone from the vault.
func (ix *Index) DeleteWhiteboard(ctx context.Context, rel string) error {
	if _, err := ix.db.ExecContext(ctx, `DELETE FROM whiteboards WHERE path = ?`, rel); err != nil {
		return fmt.Errorf("delete whiteboard %s: %w", rel, err)
	}
	return nil
}

// ListWhiteboards returns every indexed whiteboard ordered by path.
func (ix *Index) ListWhiteboards(ctx context.Context) ([]WhiteboardRow, error) {
	rows, err := ix.db.QueryContext(ctx, `
		SELECT path, element_count, content_hash, has_files, size, mtime
		FROM whiteboards ORDER BY path`)
	if err != nil {
		return nil, fmt.Errorf("list whiteboards: %w", err)
	}
	defer rows.Close()

	out := []WhiteboardRow{}
	for rows.Next() {
		var row WhiteboardRow
		var hasFiles int
		if err := rows.Scan(&row.Path, &row.ElementCount, &row.ContentHash, &hasFiles, &row.Size, &row.Mtime); err != nil {
			return nil, fmt.Errorf("scan whiteboard: %w", err)
		}
		row.HasFiles = hasFiles != 0
		out = append(out, row)
	}
	return out, rows.Err()
}

// WhiteboardSearchFilter narrows a whiteboard path search. Terms match
// case-insensitively as substrings; an empty Terms lists every board.
type WhiteboardSearchFilter struct {
	Terms      []string
	NegTerms   []string
	PathPrefix string
	Limit      int
	Offset     int
}

// SearchWhiteboards returns indexed boards whose paths match all positive
// terms and none of the negative terms, ordered by path. Total is the full
// match count before pagination.
func (ix *Index) SearchWhiteboards(ctx context.Context, f WhiteboardSearchFilter) ([]SearchHit, int, error) {
	where := []string{"1=1"}
	args := []any{}
	for _, term := range f.Terms {
		term = strings.TrimSpace(term)
		if term == "" {
			continue
		}
		where = append(where, `lower(path) LIKE ? ESCAPE '\'`)
		args = append(args, likeContains(term))
	}
	for _, term := range f.NegTerms {
		term = strings.TrimSpace(term)
		if term == "" {
			continue
		}
		where = append(where, `lower(path) NOT LIKE ? ESCAPE '\'`)
		args = append(args, likeContains(term))
	}
	if f.PathPrefix != "" {
		where = append(where, `path LIKE ? ESCAPE '\'`)
		args = append(args, likePrefix(f.PathPrefix))
	}

	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	clause := strings.Join(where, " AND ")
	var total int
	if err := ix.db.QueryRowContext(ctx, `SELECT count(*) FROM whiteboards WHERE `+clause, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count whiteboard search hits: %w", err)
	}

	query := `SELECT path FROM whiteboards WHERE ` + clause + ` ORDER BY path LIMIT ? OFFSET ?`
	args = append(args, limit, offset)
	rows, err := ix.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("search whiteboards: %w", err)
	}
	defer rows.Close()

	hits := []SearchHit{}
	for rows.Next() {
		var rel string
		if err := rows.Scan(&rel); err != nil {
			return nil, 0, fmt.Errorf("scan whiteboard search hit: %w", err)
		}
		hits = append(hits, SearchHit{
			Path:    rel,
			Title:   whiteboardTitle(rel),
			Snippet: highlightPath(rel, f.Terms),
			Tags:    []string{},
			Type:    "whiteboard",
		})
	}
	return hits, total, rows.Err()
}

func likeContains(term string) string {
	term = strings.ToLower(term)
	term = strings.ReplaceAll(term, `\`, `\\`)
	term = strings.ReplaceAll(term, `%`, `\%`)
	term = strings.ReplaceAll(term, `_`, `\_`)
	return "%" + term + "%"
}

func whiteboardTitle(rel string) string {
	base := path.Base(rel)
	ext := path.Ext(base)
	if strings.EqualFold(ext, ".excalidraw") {
		base = strings.TrimSuffix(base, ext)
	}
	return base
}

type byteSpan struct {
	start int
	end   int
}

// highlightPath escapes a vault path and wraps each case-insensitive term
// match in <mark>. Matching is byte-based; unusual Unicode case folds that
// change byte length fall back to the escaped path without highlights.
func highlightPath(rel string, terms []string) string {
	lower := strings.ToLower(rel)
	if len(lower) != len(rel) {
		return html.EscapeString(rel)
	}
	spans := []byteSpan{}
	for _, term := range terms {
		needle := strings.ToLower(strings.TrimSpace(term))
		if needle == "" {
			continue
		}
		for from := 0; from <= len(lower)-len(needle); {
			idx := strings.Index(lower[from:], needle)
			if idx < 0 {
				break
			}
			start := from + idx
			spans = append(spans, byteSpan{start: start, end: start + len(needle)})
			from = start + len(needle)
		}
	}
	if len(spans) == 0 {
		return html.EscapeString(rel)
	}
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].start != spans[j].start {
			return spans[i].start < spans[j].start
		}
		return spans[i].end < spans[j].end
	})
	merged := spans[:0]
	for _, span := range spans {
		if len(merged) > 0 && span.start <= merged[len(merged)-1].end {
			if span.end > merged[len(merged)-1].end {
				merged[len(merged)-1].end = span.end
			}
			continue
		}
		merged = append(merged, span)
	}

	var b strings.Builder
	last := 0
	for _, span := range merged {
		b.WriteString(html.EscapeString(rel[last:span.start]))
		b.WriteString("<mark>")
		b.WriteString(html.EscapeString(rel[span.start:span.end]))
		b.WriteString("</mark>")
		last = span.end
	}
	b.WriteString(html.EscapeString(rel[last:]))
	return b.String()
}
