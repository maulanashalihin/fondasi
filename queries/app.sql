-- name: CreateUser :one
INSERT INTO users(email, password_hash) VALUES(?,?) RETURNING id, email;

-- name: GetUserByEmail :one
SELECT id, email, password_hash FROM users WHERE email=?;

-- name: CreateSession :exec
INSERT INTO sessions(token_hash, user_id, expires_at) VALUES(?,?,?);

-- name: GetSessionUser :one
SELECT u.id, u.email, s.expires_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?;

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

-- name: ListTodos :many
SELECT id, title, done FROM todos WHERE user_id=? ORDER BY id DESC LIMIT 100;

-- name: ListTodosPage :many
SELECT id, title, done FROM todos WHERE user_id=? ORDER BY id DESC LIMIT ? OFFSET ?;

-- name: CountTodos :one
SELECT COUNT(*) FROM todos WHERE user_id=?;

-- name: CreateTodo :one
INSERT INTO todos(user_id, title) VALUES(?,?) RETURNING id;

-- name: ToggleTodo :exec
UPDATE todos SET done = 1-done WHERE id=? AND user_id=?;

-- name: DeleteTodo :exec
DELETE FROM todos WHERE id=? AND user_id=?;
