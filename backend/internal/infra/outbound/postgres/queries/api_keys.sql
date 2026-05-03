-- name: FindAllApiKeysByUserID :many
SELECT * FROM api_keys WHERE user_id = $1 ORDER BY created_at DESC;

-- name: FindApiKeyByKeyHash :one
SELECT * FROM api_keys WHERE key_hash = $1 LIMIT 1;
