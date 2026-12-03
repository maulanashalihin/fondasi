-- +goose Up
ALTER TABLE users ADD COLUMN name TEXT NOT NULL DEFAULT '';

-- +goose Down
-- SQLite cannot drop a column without table rebuild; name defaults to ''
-- so down is a no-op (fresh installs never see this migration revert).
SELECT 1;
