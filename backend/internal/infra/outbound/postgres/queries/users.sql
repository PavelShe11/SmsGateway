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
SELECT device_default_is_active AS is_active,
       device_default_queue_capacity AS queue_capacity,
       device_default_balancer_weight AS balancer_weight
FROM users
WHERE id = $1;

-- name: UpdateUserDeviceDefaults :execrows
UPDATE users
SET device_default_is_active = $2,
    device_default_queue_capacity = $3,
    device_default_balancer_weight = $4
WHERE id = $1;

-- name: GetHoldDegradeToReassign :one
SELECT hold_degrade_to_reassign FROM users WHERE id = $1;

-- name: UpdateHoldDegradeToReassign :exec
UPDATE users SET hold_degrade_to_reassign = $2 WHERE id = $1;
