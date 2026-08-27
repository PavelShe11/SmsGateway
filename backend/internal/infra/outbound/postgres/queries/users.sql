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
