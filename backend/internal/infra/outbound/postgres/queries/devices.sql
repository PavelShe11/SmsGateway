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
