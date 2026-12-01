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
