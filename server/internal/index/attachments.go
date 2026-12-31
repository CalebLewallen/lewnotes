package index

import (
	"context"
	"fmt"
	"path"
	"strings"
)

// AttachmentRow is the indexed metadata for one file under the attachments
// folder. Mtime is stored in Unix nanoseconds so a quick same-size rewrite is
// not skipped by an incremental sync.
type AttachmentRow struct {
	Path   string
	SHA256 string
	Size   int64
	MIME   string
	Mtime  int64
}

// UpsertAttachment writes one attachment's metadata.
func (ix *Index) UpsertAttachment(ctx context.Context, row AttachmentRow) error {
	_, err := ix.db.ExecContext(ctx, `
		INSERT INTO attachments (path, sha256, size, mime, mtime, updated_at)
		VALUES (?, ?, ?, ?, ?, unixepoch())
		ON CONFLICT(path) DO UPDATE SET
			sha256 = excluded.sha256,
			size = excluded.size,
			mime = excluded.mime,
			mtime = excluded.mtime,
			updated_at = unixepoch()`,
		row.Path, row.SHA256, row.Size, row.MIME, row.Mtime)
	if err != nil {
		return fmt.Errorf("upsert attachment %s: %w", row.Path, err)
	}
	return nil
}

// DeleteAttachment removes metadata for a file that is gone from the vault.
func (ix *Index) DeleteAttachment(ctx context.Context, rel string) error {
	if _, err := ix.db.ExecContext(ctx, `DELETE FROM attachments WHERE path = ?`, rel); err != nil {
		return fmt.Errorf("delete attachment %s: %w", rel, err)
	}
	return nil
}

// ListAttachments returns every indexed attachment ordered by path.
func (ix *Index) ListAttachments(ctx context.Context) ([]AttachmentRow, error) {
	rows, err := ix.db.QueryContext(ctx, `SELECT path, sha256, size, mime, mtime FROM attachments ORDER BY path`)
	if err != nil {
		return nil, fmt.Errorf("list attachments: %w", err)
	}
	defer rows.Close()

	out := []AttachmentRow{}
	for rows.Next() {
		var row AttachmentRow
		if err := rows.Scan(&row.Path, &row.SHA256, &row.Size, &row.MIME, &row.Mtime); err != nil {
			return nil, fmt.Errorf("scan attachment: %w", err)
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// AttachmentReferenced reports whether any indexed note has a wikilink or embed
// that could point at the attachment. Full path, basename, and extensionless
// forms are checked because wikilinks resolve by suffix.
func (ix *Index) AttachmentReferenced(ctx context.Context, rel string) (bool, error) {
	rel = strings.TrimPrefix(strings.ReplaceAll(rel, `\`, "/"), "/")
	base := path.Base(rel)
	ext := path.Ext(base)
	noExt := strings.TrimSuffix(base, ext)
	relNoExt := strings.TrimSuffix(rel, path.Ext(rel))
	var exists int
	err := ix.db.QueryRowContext(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM links
			WHERE lower(dst_raw) = lower(?)
			   OR lower(dst_raw) = lower(?)
			   OR lower(dst_raw) = lower(?)
			   OR lower(dst_raw) = lower(?)
		)`, rel, base, relNoExt, noExt).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("check attachment references: %w", err)
	}
	return exists == 1, nil
}
