-- name: FindUserByEmail :one
SELECT * FROM users WHERE email = $1 LIMIT 1;

-- name: CreateUser :one
INSERT INTO users (email) VALUES ($1) RETURNING *;

-- name: GetUnbindStrategy :one
SELECT unbind_pending_sms_strategy FROM users WHERE id = $1;

-- name: UpdateUnbindStrategy :exec
UPDATE users SET unbind_pending_sms_strategy = $2 WHERE id = $1;

-- name: GetBalancerStrategy :one
SELECT balancer_strategy FROM users WHERE id = $1;

-- name: UpdateBalancerStrategy :exec
UPDATE users SET balancer_strategy = $2 WHERE id = $1;

-- name: GetUserDeviceDefaults :one
-- LEFT JOIN от users: слепок необязателен, и пользователь без него должен получить
-- дефолты, а не пустой результат. Значения обязаны совпадать с DEFAULT'ами
-- user_device_defaults и с COALESCE в ProvisionDeviceSettings.
SELECT
    COALESCE(udd.is_active, true)::boolean AS is_active,
    COALESCE(udd.queue_capacity, 30)::int  AS queue_capacity,
    COALESCE(udd.balancer_weight, 1)::int  AS balancer_weight
FROM users u
LEFT JOIN user_device_defaults udd ON udd.user_id = u.id
WHERE u.id = $1;

-- name: UpsertUserDeviceDefaults :exec
-- Upsert, а не UPDATE: строка заводится при первом сохранении, отдельного «создать
-- слепок» в UI нет.
INSERT INTO user_device_defaults (user_id, is_active, queue_capacity, balancer_weight)
VALUES ($1, $2, $3, $4)
ON CONFLICT (user_id) DO UPDATE
SET is_active = EXCLUDED.is_active,
    queue_capacity = EXCLUDED.queue_capacity,
    balancer_weight = EXCLUDED.balancer_weight;

-- name: GetHoldDegradeToReassign :one
SELECT hold_degrade_to_reassign FROM users WHERE id = $1;

-- name: UpdateHoldDegradeToReassign :exec
UPDATE users SET hold_degrade_to_reassign = $2 WHERE id = $1;
