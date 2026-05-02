-- name: CreateOtpCode :one
INSERT INTO otp_codes (user_id, code_hash, expires_at)
VALUES ($1, $2, $3)
RETURNING *;

-- name: FindLatestOtpByUserID :one
SELECT * FROM otp_codes
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT 1;

-- name: DeleteOtpCodesByUserID :exec
DELETE FROM otp_codes WHERE user_id = $1;
