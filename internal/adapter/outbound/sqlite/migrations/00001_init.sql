-- +goose Up
CREATE TABLE IF NOT EXISTS tasks (
    id         TEXT    PRIMARY KEY,
    title      TEXT    NOT NULL,
    done       INTEGER NOT NULL DEFAULT 0,
    version    INTEGER NOT NULL DEFAULT 0,
    created_at TEXT    NOT NULL,
    updated_at TEXT    NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_tasks_created_at ON tasks (created_at);
CREATE INDEX IF NOT EXISTS idx_tasks_done ON tasks (done);

-- +goose Down
DROP TABLE IF EXISTS tasks;
