-- name: CreateSms :one
INSERT INTO sms (user_id, message, phone_number, direction, status, device_id, sim_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, user_id, message, phone_number, direction, status, error_message, device_id, device_took_id, sim_id, sim_took_id, created_at, updated_at;

-- name: CreateIncomingSms :one
INSERT INTO sms (user_id, message, phone_number, direction, status, device_took_id, sim_took_id)
VALUES ($1, $2, $3, 'incoming', 'pending', $4, $5)
RETURNING id, user_id, message, phone_number, direction, status, error_message, device_id, device_took_id, sim_id, sim_took_id, created_at, updated_at;

-- name: FindSmsByID :one
SELECT
    s.id, s.user_id, s.message, s.phone_number, s.direction, s.status, s.error_message,
    s.device_id, s.device_took_id, s.sim_id, s.sim_took_id, s.created_at, s.updated_at,
    d_took.name AS device_took_name,
    s_took.slot AS sim_took_slot
FROM sms s
LEFT JOIN devices d_took ON d_took.id = s.device_took_id
LEFT JOIN sims s_took ON s_took.id = s.sim_took_id
WHERE s.id = $1 AND s.user_id = $2
LIMIT 1;

-- name: UpdateSmsStatus :exec
UPDATE sms
SET status = $1, error_message = $2, updated_at = NOW()
WHERE id = $3 AND user_id = $4;

-- name: UpdateSmsDeviceTook :exec
UPDATE sms SET device_took_id = $1, sim_took_id = $2, status = $3, error_message = $4, updated_at = NOW()
WHERE id = $5 AND device_took_id = $1;

-- name: DeleteSms :exec
DELETE FROM sms WHERE id = $1 AND user_id = $2;

-- name: ResetProcessingSmsForDevice :exec
UPDATE sms
SET status = 'pending', device_took_id = NULL, sim_took_id = NULL, updated_at = NOW()
WHERE status = 'processing'
  AND device_took_id = $1;

-- name: ListSms :many
SELECT
    s.id, s.user_id, s.message, s.phone_number, s.direction, s.status, s.error_message,
    s.device_id, s.device_took_id, s.sim_id, s.sim_took_id, s.created_at, s.updated_at,
    d_took.name AS device_took_name,
    s_took.slot AS sim_took_slot
FROM sms s
LEFT JOIN devices d_took ON d_took.id = s.device_took_id
LEFT JOIN sims s_took ON s_took.id = s.sim_took_id
WHERE s.user_id = @user_id
  AND (@search::text = '' OR s.message ILIKE '%' || @search || '%' OR s.phone_number ILIKE '%' || @search || '%')
  AND (@filter_status::text = '' OR s.status = ANY(string_to_array(@filter_status, ',')))
  AND (@filter_direction::text = '' OR s.direction::text = @filter_direction)
  AND (@filter_phone::text = '' OR s.phone_number ILIKE '%' || @filter_phone || '%')
  AND (@filter_device::text = '' OR s.device_id::text = @filter_device OR s.device_took_id::text = @filter_device)
  AND (@date_from::timestamp = '0001-01-01' OR s.created_at >= @date_from)
  AND (@date_to::timestamp = '0001-01-01' OR s.created_at <= @date_to)
ORDER BY
    CASE WHEN @sort_desc::bool THEN NULL END,
    CASE WHEN @sort_desc::bool THEN s.created_at END DESC,
    s.created_at ASC
LIMIT @page_size OFFSET @page_offset;

-- name: CountSms :one
SELECT COUNT(*)
FROM sms s
WHERE s.user_id = @user_id
  AND (@search::text = '' OR s.message ILIKE '%' || @search || '%' OR s.phone_number ILIKE '%' || @search || '%')
  AND (@filter_status::text = '' OR s.status = ANY(string_to_array(@filter_status, ',')))
  AND (@filter_direction::text = '' OR s.direction::text = @filter_direction)
  AND (@filter_phone::text = '' OR s.phone_number ILIKE '%' || @filter_phone || '%')
  AND (@filter_device::text = '' OR s.device_id::text = @filter_device OR s.device_took_id::text = @filter_device)
  AND (@date_from::timestamp = '0001-01-01' OR s.created_at >= @date_from)
  AND (@date_to::timestamp = '0001-01-01' OR s.created_at <= @date_to);

-- name: CountSmsByStatus :many
SELECT s.status, COUNT(*) AS count
FROM sms s
WHERE s.user_id = $1
GROUP BY s.status;

-- name: FindPendingSmsForDevice :one
SELECT
    s.id, s.user_id, s.message, s.phone_number, s.direction, s.status, s.error_message,
    s.device_id, s.device_took_id, s.sim_id, s.sim_took_id, s.created_at, s.updated_at,
    sim.slot AS sim_slot
FROM sms s
LEFT JOIN sims sim ON sim.id = s.sim_id
WHERE s.user_id = $1
  AND s.direction = 'outgoing'
  AND s.status = 'pending'
  AND EXISTS (SELECT 1 FROM devices d WHERE d.id = $2 AND d.is_active = true)
  AND (
    (s.device_id IS NULL AND s.sim_id IS NULL)
    OR s.device_id = $2
    OR (s.sim_id IS NOT NULL AND sim.device_id = $2)
  )
ORDER BY s.created_at ASC
LIMIT 1;

-- name: ClaimSmsForDevice :execrows
UPDATE sms
SET status = 'processing', device_took_id = $1, updated_at = NOW()
WHERE id = $2 AND status = 'pending';

-- name: CountSmsByStatusForPeriod :many
SELECT status, COUNT(*) AS count
FROM sms
WHERE user_id = $1
  AND direction = 'outgoing'
  AND ($2::timestamptz = '0001-01-01'::timestamptz OR created_at >= $2)
GROUP BY status;

-- name: CountIncomingForPeriod :one
SELECT COUNT(*) FROM sms
WHERE user_id = $1
  AND direction = 'incoming'
  AND ($2::timestamptz = '0001-01-01'::timestamptz OR created_at >= $2);

-- name: CreateIncomingSmsBatch :exec
INSERT INTO sms (user_id, message, phone_number, direction, status, device_took_id, sim_took_id)
SELECT $1::uuid,
       unnest($2::text[]),
       unnest($3::text[]),
       'incoming',
       'pending',
       $4::uuid,
       NULLIF(unnest($5::text[]), '')::uuid;
