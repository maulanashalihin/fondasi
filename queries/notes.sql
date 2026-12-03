-- name: ListNotesPage :many
SELECT id, title, body FROM notes WHERE user_id=? ORDER BY id DESC LIMIT ? OFFSET ?;

-- name: CountNotes :one
SELECT COUNT(*) FROM notes WHERE user_id=?;

-- name: SearchNotesPage :many
SELECT id, title, body FROM notes WHERE user_id=? AND (instr(lower(title), lower(?)) > 0 OR instr(lower(body), lower(?)) > 0) ORDER BY id DESC LIMIT ? OFFSET ?;

-- name: CountNotesSearch :one
SELECT COUNT(*) FROM notes WHERE user_id=? AND (instr(lower(title), lower(?)) > 0 OR instr(lower(body), lower(?)) > 0);

-- name: CreateNote :one
INSERT INTO notes(user_id, title, body) VALUES(?,?,?) RETURNING id;

-- name: GetNote :one
SELECT id, title, body FROM notes WHERE id=? AND user_id=?;

-- name: UpdateNote :exec
UPDATE notes SET title=?, body=? WHERE id=? AND user_id=?;

-- name: DeleteNote :exec
DELETE FROM notes WHERE id=? AND user_id=?;
