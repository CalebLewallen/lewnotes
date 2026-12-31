-- 0006: whiteboard metadata. Excalidraw files are opaque vault files; this
-- table is a rebuildable index used by GET /api/v1/whiteboards.

CREATE TABLE whiteboards (
    path          TEXT PRIMARY KEY,
    element_count INTEGER NOT NULL DEFAULT 0,
    content_hash  TEXT NOT NULL,
    has_files     INTEGER NOT NULL DEFAULT 0,
    size          INTEGER NOT NULL DEFAULT 0,
    mtime         INTEGER NOT NULL DEFAULT 0,
    updated_at    INTEGER NOT NULL DEFAULT (unixepoch())
);
