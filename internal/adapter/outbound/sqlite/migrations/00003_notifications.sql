-- +goose Up
ALTER TABLE users ADD COLUMN telegram_chat_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN notifications_enabled INTEGER NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS telegram_connect_tokens (
    token      TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TEXT NOT NULL,
    used_at    TEXT,
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_connect_tokens_user ON telegram_connect_tokens (user_id);

-- +goose Down
DROP TABLE IF EXISTS telegram_connect_tokens;
-- SQLite cannot drop columns without rebuilding the table; the two added
-- columns are harmless and are left in place on a down migration.
