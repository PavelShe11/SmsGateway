-- name: CreateBindingCode :one
INSERT INTO device_binding_codes (user_id, code, expires_at)
VALUES ($1, $2, $3)
RETURNING *;

-- name: FindBindingCodeByCode :one
SELECT * FROM device_binding_codes WHERE code = $1 LIMIT 1;

-- name: DeleteBindingCode :exec
DELETE FROM device_binding_codes WHERE id = $1;

-- name: DeleteExpiredBindingCodes :exec
DELETE FROM device_binding_codes WHERE expires_at < NOW();

-- name: FindBindingCodeByID :one
SELECT * FROM device_binding_codes WHERE id = $1 LIMIT 1;