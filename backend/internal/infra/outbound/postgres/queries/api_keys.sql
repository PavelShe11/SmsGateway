-- name: FindAllApiKeysByUserID :many
SELECT * FROM api_keys WHERE user_id = $1 ORDER BY created_at DESC;

-- name: FindApiKeyByKeyHash :one
SELECT * FROM api_keys WHERE key_hash = $1 LIMIT 1;

-- name: CreateApiKey :one
INSERT INTO api_keys (id, user_id, name, key_hash)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: UpdateApiKeyIsActive :exec
UPDATE api_keys SET is_active = $1 WHERE id = $2 AND user_id = $3;

-- name: UpdateApiKeyLastUsedAt :exec
-- Интервал должен совпадать с apiKeyLastUsedInterval в service/api_key.go.
UPDATE api_keys
SET last_used_at = NOW()
WHERE id = $1
  AND (last_used_at IS NULL OR last_used_at <= NOW() - INTERVAL '4 hours');

-- name: DeleteApiKey :exec
DELETE FROM api_keys WHERE id = $1 AND user_id = $2;
