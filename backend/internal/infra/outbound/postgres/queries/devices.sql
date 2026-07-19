-- name: FindAllDevicesByUserID :many
SELECT d.*,
  (SELECT COUNT(*) FROM sms s WHERE s.device_id = d.id AND s.status = 'pending')::int AS queue
FROM devices d
WHERE d.user_id = $1
ORDER BY d.created_at DESC;

-- name: FindDeviceByID :one
SELECT d.*,
  (SELECT COUNT(*) FROM sms s WHERE s.device_id = d.id AND s.status = 'pending')::int AS queue
FROM devices d
WHERE d.id = $1 AND d.user_id = $2
LIMIT 1;

-- name: UpdateDeviceSettings :exec
UPDATE devices
SET is_active = COALESCE(sqlc.narg('is_active'), is_active),
    to_sim = COALESCE(sqlc.narg('to_sim'), to_sim),
    sms_delay = COALESCE(sqlc.narg('sms_delay'), sms_delay),
    name = COALESCE(sqlc.narg('name'), name)
WHERE id = $1 AND user_id = $2;

-- name: DeleteDevice :exec
DELETE FROM devices WHERE id = $1 AND user_id = $2;

-- name: CreateDevice :one
INSERT INTO devices (user_id, token_hash, name, short_id, android_id)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: FindDeviceByTokenHash :one
SELECT * FROM devices WHERE token_hash = $1 LIMIT 1;

-- name: UpdateDeviceHeartbeat :exec
UPDATE devices
SET battery         = $2,
    is_charging     = $3,
    sim_list        = $4,
    agent_version   = COALESCE($5, agent_version),
    android_version = COALESCE($6, android_version),
    is_online       = true,
    last_online_at  = NOW()
WHERE id = $1;

-- name: SetDeviceOnline :exec
UPDATE devices SET is_online = $2, last_online_at = NOW() WHERE id = $1;

-- name: GetDeviceStatsSummary :one
SELECT
  COUNT(*)::int AS total,
  COALESCE(SUM(CASE WHEN is_online THEN 1 ELSE 0 END), 0)::int AS online,
  COALESCE(SUM((SELECT COUNT(*) FROM sms s WHERE s.device_id = d.id AND s.status = 'pending')), 0)::int AS total_queue
FROM devices d
WHERE d.user_id = $1;

-- name: GetMinBatteryDevice :one
SELECT id, name, battery::int FROM devices
WHERE user_id = $1
ORDER BY battery ASC
LIMIT 1;

-- name: FindDeviceByUserIDAndAndroidID :one
SELECT d.*,
  (SELECT COUNT(*) FROM sms s WHERE s.device_id = d.id AND s.status = 'pending')::int AS queue
FROM devices d
WHERE d.user_id = $1 AND d.android_id = $2
LIMIT 1;

-- name: RebindDevice :one
UPDATE devices SET token_hash = $2 WHERE id = $1 RETURNING *;

-- name: GetDeviceUserID :one
SELECT user_id FROM devices WHERE id = $1;
