-- name: CreateSms :one
INSERT INTO sms (user_id, message, phone_number, direction, status, device_id, to_sim)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: FindSmsByID :one
SELECT
    s.*,
    d_took.name AS device_took_name
FROM sms s
LEFT JOIN devices d_took ON d_took.id = s.device_took_id
WHERE s.id = $1 AND s.user_id = $2
LIMIT 1;

-- name: UpdateSmsStatus :exec
UPDATE sms SET status = $1, updated_at = NOW() WHERE id = $2 AND user_id = $3;

-- name: UpdateSmsDeviceTook :exec
UPDATE sms SET device_took_id = $1, status = $2, updated_at = NOW() WHERE id = $3;

-- name: DeleteSms :exec
DELETE FROM sms WHERE id = $1 AND user_id = $2;

-- name: ListSms :many
SELECT
    s.*,
    d_took.name AS device_took_name
FROM sms s
LEFT JOIN devices d_took ON d_took.id = s.device_took_id
WHERE s.user_id = @user_id
  AND (@search::text = '' OR s.message ILIKE '%' || @search || '%' OR s.phone_number ILIKE '%' || @search || '%')
  AND (@filter_status::text = '' OR s.status::text = ANY(string_to_array(@filter_status, ',')))
  AND (@filter_phone::text = '' OR s.phone_number ILIKE '%' || @filter_phone || '%')
  AND (@filter_device::text = '' OR s.device_id::text = @filter_device)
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
  AND (@filter_status::text = '' OR s.status::text = ANY(string_to_array(@filter_status, ',')))
  AND (@filter_phone::text = '' OR s.phone_number ILIKE '%' || @filter_phone || '%')
  AND (@filter_device::text = '' OR s.device_id::text = @filter_device)
  AND (@date_from::timestamp = '0001-01-01' OR s.created_at >= @date_from)
  AND (@date_to::timestamp = '0001-01-01' OR s.created_at <= @date_to);

-- name: CountSmsByStatus :many
SELECT status::text, COUNT(*) AS count
FROM sms
WHERE user_id = $1
GROUP BY status;

-- name: FindPendingSmsForDevice :one
SELECT id, user_id, message, phone_number, direction, status, device_id, device_took_id, to_sim, created_at, updated_at
FROM sms
WHERE user_id = $1
  AND direction = 'outgoing'
  AND status = 'pending'
  AND (device_id IS NULL OR device_id = $2)
ORDER BY created_at ASC
LIMIT 1;
