-- Per-user preferences (appearance and future client choices). Preferences are
-- server state, not vault content: deleting the database only resets defaults.
CREATE TABLE preferences (
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    key        TEXT NOT NULL,
    value      TEXT NOT NULL,
    updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (user_id, key)
);
