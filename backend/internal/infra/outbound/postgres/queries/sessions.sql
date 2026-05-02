-- name: CreateSession :one
INSERT INTO sessions (user_id, token_hash, expires_at)
VALUES ($1, $2, $3)
RETURNING *;

-- name: FindSessionByTokenHash :one
SELECT * FROM sessions WHERE token_hash = $1 LIMIT 1;

-- name: UpdateSessionExpiry :exec
UPDATE sessions SET expires_at = $2 WHERE id = $1;

-- name: DeleteSessionByID :exec
DELETE FROM sessions WHERE id = $1;
