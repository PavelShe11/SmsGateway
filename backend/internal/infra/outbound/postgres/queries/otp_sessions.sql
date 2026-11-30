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

-- name: ConsumeOtpAttempt :one
UPDATE otp_sessions SET attempts = attempts + 1
WHERE id = $1 AND attempts < $2
RETURNING attempts;

-- name: DeleteOtpSessionByID :exec
DELETE FROM otp_sessions WHERE id = $1;
