-- name: FindAllDevicesByUserID :many
SELECT * FROM devices WHERE user_id = $1 ORDER BY created_at DESC;

-- name: FindDeviceByID :one
SELECT * FROM devices WHERE id = $1 AND user_id = $2 LIMIT 1;

-- name: UpdateDeviceSettings :exec
UPDATE devices
SET is_active = COALESCE(sqlc.narg('is_active'), is_active),
    to_sim = COALESCE(sqlc.narg('to_sim'), to_sim),
    sms_delay = COALESCE(sqlc.narg('sms_delay'), sms_delay)
WHERE id = $1 AND user_id = $2;

-- name: DeleteDevice :exec
DELETE FROM devices WHERE id = $1 AND user_id = $2;

-- name: CreateDevice :one
INSERT INTO devices (user_id, token_hash, name)
VALUES ($1, $2, $3)
RETURNING *;

-- name: FindDeviceByTokenHash :one
SELECT * FROM devices WHERE token_hash = $1 LIMIT 1;

-- name: UpdateDeviceHeartbeat :exec
UPDATE devices
SET battery        = $2,
    is_charging    = $3,
    sim_list       = $4,
    is_online      = true,
    last_online_at = NOW()
WHERE id = $1;

-- name: SetDeviceOnline :exec
UPDATE devices SET is_online = $2, last_online_at = NOW() WHERE id = $1;
