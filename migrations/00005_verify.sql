-- +goose Up
ALTER TABLE users ADD COLUMN email_verified_at DATETIME;
CREATE TABLE IF NOT EXISTS email_verifications (
  token_hash TEXT PRIMARY KEY,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at DATETIME NOT NULL,
  used_at DATETIME,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE IF EXISTS email_verifications;
-- SQLite cannot drop columns on old versions; verified_at stays nullable and unused.
