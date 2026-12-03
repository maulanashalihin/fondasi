-- +goose Up
ALTER TABLE users ADD COLUMN role TEXT NOT NULL DEFAULT 'user';

-- +goose Down
-- SQLite cannot drop a column without table rebuild; role defaults to 'user'
-- so down is a no-op (fresh installs never see this migration revert).
SELECT 1;
