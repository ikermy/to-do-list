-- +goose Up
ALTER TABLE tasks ADD COLUMN due_at TEXT;
ALTER TABLE tasks ADD COLUMN reminder_sent_at TEXT;

CREATE INDEX IF NOT EXISTS idx_tasks_due
    ON tasks (due_at)
    WHERE due_at IS NOT NULL AND reminder_sent_at IS NULL AND done = 0;

-- +goose Down
DROP INDEX IF EXISTS idx_tasks_due;
-- SQLite cannot drop columns without rebuilding the table; the two added
-- nullable columns are harmless and are left in place on a down migration.
