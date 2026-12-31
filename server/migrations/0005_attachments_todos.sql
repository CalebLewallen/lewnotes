-- 0005: attachment metadata and the todo line index. Both are derived from
-- vault files and rebuilt by the scanner; SQLite is never the source of truth.

CREATE TABLE attachments (
    path       TEXT PRIMARY KEY,
    sha256     TEXT NOT NULL,
    size       INTEGER NOT NULL,
    mime       TEXT NOT NULL,
    mtime      INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX attachments_sha256 ON attachments(sha256);

CREATE TABLE todos (
    file_path       TEXT NOT NULL,
    line_no         INTEGER NOT NULL,
    line_hash       TEXT NOT NULL,
    raw             TEXT NOT NULL,
    completed       INTEGER NOT NULL DEFAULT 0,
    completion_date TEXT NOT NULL DEFAULT '',
    priority        TEXT NOT NULL DEFAULT '',
    creation_date   TEXT NOT NULL DEFAULT '',
    description     TEXT NOT NULL DEFAULT '',
    due_date        TEXT NOT NULL DEFAULT '',
    projects        TEXT NOT NULL DEFAULT '[]',
    contexts        TEXT NOT NULL DEFAULT '[]',
    meta            TEXT NOT NULL DEFAULT '{}',
    PRIMARY KEY (file_path, line_no)
);
CREATE INDEX todos_completed ON todos(completed);
CREATE INDEX todos_due_date ON todos(due_date);
CREATE INDEX todos_line_hash ON todos(line_hash);

CREATE TABLE todo_tokens (
    file_path TEXT NOT NULL,
    line_no   INTEGER NOT NULL,
    kind      TEXT NOT NULL,
    name      TEXT NOT NULL,
    PRIMARY KEY (file_path, line_no, kind, name)
);
CREATE INDEX todo_tokens_name ON todo_tokens(kind, name);

CREATE VIRTUAL TABLE todos_fts USING fts5(
    file_path UNINDEXED,
    line_no UNINDEXED,
    raw,
    description,
    tokenize = 'unicode61 remove_diacritics 2'
);
