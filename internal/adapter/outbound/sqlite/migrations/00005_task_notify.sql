-- +goose Up
ALTER TABLE tasks ADD COLUMN notify_telegram INTEGER NOT NULL DEFAULT 1;

-- +goose Down
-- SQLite cannot drop columns without rebuilding the table; the added column is
-- harmless and is left in place on a down migration.
