-- name: CreateUser :one
INSERT INTO users(email, name, password_hash) VALUES(?,?,?) RETURNING id, email;

-- name: GetUserByEmail :one
SELECT id, email, name, password_hash, google_id, email_verified_at, role FROM users WHERE email=?;

-- name: CreateSession :exec
INSERT INTO sessions(token_hash, user_id, expires_at) VALUES(?,?,?);

-- name: GetSessionUser :one
SELECT u.id, u.email, u.name, u.role, s.expires_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash=?;

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id=?;

-- name: CreateReset :exec
INSERT INTO password_resets(token_hash, user_id, expires_at) VALUES(?,?, datetime('now','+1 hour'));

-- name: GetReset :one
SELECT user_id, expires_at, used_at FROM password_resets WHERE token_hash=?;

-- name: MarkResetUsed :exec
UPDATE password_resets SET used_at=CURRENT_TIMESTAMP WHERE token_hash=?;

-- name: UpdatePassword :exec
UPDATE users SET password_hash=? WHERE id=?;

-- name: CreateEmailVerification :exec
INSERT INTO email_verifications(token_hash, user_id, expires_at) VALUES(?,?, datetime('now','+24 hour'));

-- name: GetEmailVerification :one
SELECT user_id, expires_at, used_at FROM email_verifications WHERE token_hash=?;

-- name: MarkEmailVerificationUsed :exec
UPDATE email_verifications SET used_at=CURRENT_TIMESTAMP WHERE token_hash=?;

-- name: MarkUserVerified :exec
UPDATE users SET email_verified_at=CURRENT_TIMESTAMP WHERE id=?;

-- name: GetUserByGoogleID :one
SELECT id, email, name, password_hash, google_id, email_verified_at, role FROM users WHERE google_id=?;

-- name: CreateGoogleUser :one
INSERT INTO users(email, name, password_hash, google_id, email_verified_at) VALUES(?,?,'',?,CURRENT_TIMESTAMP) RETURNING id, email;

-- name: LinkGoogleAccount :exec
UPDATE users SET google_id=?, email_verified_at=CURRENT_TIMESTAMP WHERE id=?;

-- name: UpdateUserName :exec
UPDATE users SET name=? WHERE id=?;

-- name: DeleteOtherSessions :exec
DELETE FROM sessions WHERE user_id=? AND token_hash<>?;
