-- name: CreateBindingSession :one
INSERT INTO device_binding_sessions (user_id, expires_at)
VALUES ($1, $2)
RETURNING *;

-- name: FindBindingSessionByID :one
SELECT * FROM device_binding_sessions WHERE id = $1 LIMIT 1;

-- name: DeleteBindingSession :exec
DELETE FROM device_binding_sessions WHERE id = $1;

-- name: DeleteExpiredBindingSessions :exec
DELETE FROM device_binding_sessions WHERE expires_at < NOW();
