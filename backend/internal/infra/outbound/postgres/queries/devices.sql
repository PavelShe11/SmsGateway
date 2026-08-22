-- name: FindAllDevicesByUserID :many
SELECT d.*,
  (SELECT COUNT(*) FROM sms s
   WHERE s.assigned_device_id = d.id AND s.status IN ('pending', 'processing'))::int AS queue,
  -- Адресовано этому телефону (device_id = d.id), но гейт ещё не назначил место
  -- (assigned_device_id IS NULL) — реальный бэклог сверх того, что уже "занято".
  -- assigned_device_id для такой SMS не может стать ЧУЖИМ, пока устройство d.id
  -- принадлежит владельцу этой SMS (см. FindPendingSmsForDevice — единственный путь
  -- переназначения чужому требует, чтобы исходное устройство уже не принадлежало
  -- владельцу), поэтому "не назначено" здесь однозначно и не пересекается с queue.
  (SELECT COUNT(*) FROM sms s
   WHERE s.device_id = d.id AND s.assigned_device_id IS NULL AND s.status = 'pending')::int AS backlog
FROM devices d
WHERE d.user_id = $1
ORDER BY d.created_at DESC;

-- name: FindDeviceByID :one
SELECT d.*,
  (SELECT COUNT(*) FROM sms s
   WHERE s.assigned_device_id = d.id AND s.status IN ('pending', 'processing'))::int AS queue,
  (SELECT COUNT(*) FROM sms s
   WHERE s.device_id = d.id AND s.assigned_device_id IS NULL AND s.status = 'pending')::int AS backlog
FROM devices d
WHERE d.id = $1 AND d.user_id = $2
LIMIT 1;

-- name: FindDeviceByIDRaw :one
SELECT * FROM devices WHERE id = $1 LIMIT 1;

-- name: UpdateDeviceSettings :exec
-- clear_default_sim — отдельный явный флаг, а не просто NULL в default_sim_id: COALESCE не
-- может отличить "поле не прислали, не трогать" от "прислали null, очистить" (оба на входе
-- SQL NULL). Флаг снимает эту неоднозначность.
UPDATE devices
SET is_active = COALESCE(sqlc.narg('is_active'), is_active),
    default_sim_id = CASE
        WHEN sqlc.arg('clear_default_sim')::bool THEN NULL
        ELSE COALESCE(sqlc.narg('default_sim_id'), default_sim_id)
    END,
    name = COALESCE(sqlc.narg('name'), name),
    queue_capacity = COALESCE(sqlc.narg('queue_capacity'), queue_capacity)
WHERE id = $1 AND user_id = $2;

-- name: DeleteDevice :exec
DELETE FROM devices WHERE id = $1 AND user_id = $2;

-- name: CreateDevice :one
INSERT INTO devices (user_id, name, short_id, android_id)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateDeviceHeartbeat :exec
UPDATE devices
SET battery         = $2,
    is_charging     = $3,
    agent_version   = COALESCE($4, agent_version),
    android_version = COALESCE($5, android_version),
    is_online       = true,
    last_online_at  = NOW()
WHERE id = $1;

-- name: SetDeviceOnline :exec
UPDATE devices SET is_online = $2, last_online_at = NOW() WHERE id = $1;

-- name: GetDeviceStatsSummary :one
SELECT
  COUNT(*)::int AS total,
  COALESCE(SUM(CASE WHEN is_online THEN 1 ELSE 0 END), 0)::int AS online,
  COALESCE(SUM((SELECT COUNT(*) FROM sms s
                WHERE s.assigned_device_id = d.id
                  AND s.status IN ('pending', 'processing'))), 0)::int AS total_queue,
  COALESCE(SUM((SELECT COUNT(*) FROM sms s
                WHERE s.device_id = d.id AND s.assigned_device_id IS NULL
                  AND s.status = 'pending')), 0)::int AS total_backlog
FROM devices d
WHERE d.user_id = $1;

-- name: GetMinBatteryDevice :one
SELECT id, name, battery::int FROM devices
WHERE user_id = $1
ORDER BY battery ASC
LIMIT 1;

-- name: FindDeviceByAndroidID :one
SELECT d.*,
  (SELECT COUNT(*) FROM sms s
   WHERE s.assigned_device_id = d.id AND s.status IN ('pending', 'processing'))::int AS queue,
  (SELECT COUNT(*) FROM sms s
   WHERE s.device_id = d.id AND s.assigned_device_id IS NULL AND s.status = 'pending')::int AS backlog
FROM devices d
WHERE d.android_id = $1
LIMIT 1;

-- name: SetDeviceOwner :exec
UPDATE devices SET user_id = $2 WHERE id = $1;

-- name: GetDeviceUserID :one
SELECT user_id FROM devices WHERE id = $1;
