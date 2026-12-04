-- +goose Up
-- SQLite forbids UNIQUE in ADD COLUMN, so the column is plain nullable
-- and uniqueness comes from the index (NULLs stay distinct, so many
-- unlinked users coexist — same semantics as laju/dulak).
ALTER TABLE users ADD COLUMN google_id TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_google_id ON users(google_id);

-- +goose Down
DROP INDEX IF EXISTS idx_users_google_id;
-- Column itself stays (SQLite rebuild needed to drop it); NULL means
-- "no linked account" so a leftover column is harmless.
SELECT 1;
