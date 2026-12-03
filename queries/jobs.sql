-- name: EnqueueJob :one
INSERT INTO jobs(kind, payload) VALUES(?,?) RETURNING id;

-- name: ClaimJob :one
UPDATE jobs SET attempts = attempts + 1, run_at = datetime('now', '+60 seconds')
WHERE id = (SELECT id FROM jobs WHERE run_at <= CURRENT_TIMESTAMP ORDER BY id LIMIT 1)
RETURNING id, kind, payload, attempts;

-- name: DeleteJob :exec
DELETE FROM jobs WHERE id = ?;

-- name: CountJobs :one
SELECT COUNT(*) FROM jobs;

-- name: FailJob :exec
UPDATE jobs SET run_at = datetime('now', '+5 minutes') WHERE id = ?;
