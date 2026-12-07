-- +goose Up
CREATE TABLE IF NOT EXISTS users (
    id          TEXT    PRIMARY KEY,
    telegram_id INTEGER NOT NULL UNIQUE,
    username    TEXT    NOT NULL DEFAULT '',
    first_name  TEXT    NOT NULL DEFAULT '',
    last_name   TEXT    NOT NULL DEFAULT '',
    photo_url   TEXT    NOT NULL DEFAULT '',
    created_at  TEXT    NOT NULL
);

-- Guest user backs the single-user mode when Telegram auth is disabled.
INSERT INTO users (id, telegram_id, username, first_name, last_name, photo_url, created_at)
VALUES ('guest', 0, '', 'Guest', '', '', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
ON CONFLICT (id) DO NOTHING;

-- Rebuild tasks to add a NOT NULL user_id (SQLite cannot add constraints).
CREATE TABLE tasks_new (
    id         TEXT    PRIMARY KEY,
    user_id    TEXT    NOT NULL REFERENCES users(id),
    title      TEXT    NOT NULL,
    done       INTEGER NOT NULL DEFAULT 0,
    version    INTEGER NOT NULL DEFAULT 0,
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL
);

INSERT INTO tasks_new (id, user_id, title, done, version, created_at, updated_at)
SELECT id, 'guest', title, done, version, created_at, updated_at FROM tasks;

DROP TABLE tasks;
ALTER TABLE tasks_new RENAME TO tasks;

CREATE INDEX IF NOT EXISTS idx_tasks_user ON tasks (user_id, done, created_at);
CREATE INDEX IF NOT EXISTS idx_tasks_created_at ON tasks (created_at);

CREATE TABLE IF NOT EXISTS sessions (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions (user_id);

-- +goose Down
DROP TABLE IF EXISTS sessions;

CREATE TABLE tasks_old (
    id         TEXT    PRIMARY KEY,
    title      TEXT    NOT NULL,
    done       INTEGER NOT NULL DEFAULT 0,
    version    INTEGER NOT NULL DEFAULT 0,
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL
);

INSERT INTO tasks_old (id, title, done, version, created_at, updated_at)
SELECT id, title, done, version, created_at, updated_at FROM tasks;

DROP TABLE tasks;
ALTER TABLE tasks_old RENAME TO tasks;

CREATE INDEX IF NOT EXISTS idx_tasks_created_at ON tasks (created_at);
CREATE INDEX IF NOT EXISTS idx_tasks_done ON tasks (done);

DROP TABLE IF EXISTS users;
