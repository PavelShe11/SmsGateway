-- name: CreateOtpSession :one
INSERT INTO otp_sessions (user_id, code_hash, expires_at)
VALUES ($1, $2, $3)
RETURNING *;

-- name: FindLatestOtpSessionByUserID :one
SELECT * FROM otp_sessions
WHERE user_id = $1
ORDER BY created_at DESC
LIMIT 1;

-- name: DeleteOtpSessionsByUserID :exec
DELETE FROM otp_sessions WHERE user_id = $1;
