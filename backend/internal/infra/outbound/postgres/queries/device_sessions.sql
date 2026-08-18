-- name: UpsertDeviceSession :one
INSERT INTO device_sessions (device_id, user_id, token_hash)
VALUES ($1, $2, $3)
ON CONFLICT (device_id, user_id) DO UPDATE SET token_hash = EXCLUDED.token_hash, created_at = NOW()
RETURNING *;

-- name: FindDeviceSessionByTokenHash :one
SELECT * FROM device_sessions WHERE token_hash = $1 LIMIT 1;
