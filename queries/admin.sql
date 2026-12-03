-- name: ListUsers :many
SELECT id, email, role, email_verified_at FROM users ORDER BY id LIMIT ? OFFSET ?;

-- name: CountUsers :one
SELECT COUNT(*) FROM users;
