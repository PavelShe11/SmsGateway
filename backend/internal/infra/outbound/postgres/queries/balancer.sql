-- name: GetRoundRobinState :one
-- Якорь — сам id, ничего доставать из devices не нужно: сравнение идёт по тому же ключу,
-- по которому отсортированы кандидаты (§4). Строки может не быть (круг ещё не начинался) —
-- репозиторий трактует sql.ErrNoRows как пустое состояние, а не как ошибку.
SELECT b.last_device_id
FROM balancer_round_robin b
WHERE b.user_id = $1;

-- name: SaveRoundRobinState :exec
INSERT INTO balancer_round_robin (user_id, last_device_id)
VALUES ($1, $2)
ON CONFLICT (user_id) DO UPDATE
SET last_device_id = EXCLUDED.last_device_id, updated_at = NOW();

-- name: GetNativeWeightState :one
SELECT b.last_device_id, b.current_count
FROM balancer_native_weight b
WHERE b.user_id = $1;

-- name: SaveNativeWeightState :exec
INSERT INTO balancer_native_weight (user_id, last_device_id, current_count)
VALUES ($1, $2, $3)
ON CONFLICT (user_id) DO UPDATE
SET last_device_id = EXCLUDED.last_device_id,
    current_count  = EXCLUDED.current_count,
    updated_at     = NOW();

-- name: GetSmoothWeights :many
-- Владелец берётся транзитивно через devices.user_id — в самой таблице его нет.
-- Устройства без строки просто отсутствуют в результате: ноль и есть их стартовое
-- значение, заводить строку заранее незачем.
SELECT b.device_id, b.current_weight
FROM balancer_smooth_weight b
JOIN devices d ON d.id = b.device_id
WHERE d.user_id = $1;

-- name: SaveSmoothWeights :exec
-- Пишутся только устройства, побывавшие кандидатами в этом проходе: у остальных
-- current_weight заморожен и переписывать его нечем.
INSERT INTO balancer_smooth_weight (device_id, current_weight)
SELECT unnest(sqlc.arg(device_ids)::uuid[]), unnest(sqlc.arg(weights)::int[])
ON CONFLICT (device_id) DO UPDATE
SET current_weight = EXCLUDED.current_weight, updated_at = NOW();
