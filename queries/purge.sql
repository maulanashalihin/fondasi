-- name: PurgeExpiredSessions :execrows
DELETE FROM sessions WHERE expires_at < datetime('now');

-- name: PurgeExpiredResets :execrows
DELETE FROM password_resets WHERE expires_at < datetime('now') OR used_at IS NOT NULL;

-- name: PurgeExpiredVerifications :execrows
DELETE FROM email_verifications WHERE expires_at < datetime('now') OR used_at IS NOT NULL;
