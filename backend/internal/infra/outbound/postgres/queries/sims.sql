-- name: UpsertSimByPhoneNumber :one
-- SIM с известным номером: identity = (user_id, phone_number). Переезд SIM на другое
-- устройство/слот того же аккаунта обновляет позицию на месте (тот же id).
-- Для другого аккаунта конфликта не будет — вставится новая строка (см. описание в docs/database.md).
INSERT INTO sims (user_id, device_id, slot, operator, subscription_id, carrier_id, phone_number)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (user_id, phone_number) WHERE phone_number IS NOT NULL
DO UPDATE SET device_id = EXCLUDED.device_id, slot = EXCLUDED.slot,
              operator = EXCLUDED.operator, subscription_id = EXCLUDED.subscription_id,
              carrier_id = EXCLUDED.carrier_id
RETURNING id, user_id, device_id, slot, operator, subscription_id, carrier_id, phone_number;

-- name: UpsertSimByPosition :one
-- SIM без известного номера: нет ключа идентичности — работаем по позиции (device_id, slot), как раньше.
INSERT INTO sims (user_id, device_id, slot, operator, subscription_id, carrier_id, phone_number)
VALUES ($1, $2, $3, $4, $5, $6, NULL)
ON CONFLICT (device_id, slot) WHERE phone_number IS NULL
DO UPDATE SET operator = EXCLUDED.operator, subscription_id = EXCLUDED.subscription_id,
              carrier_id = EXCLUDED.carrier_id
RETURNING id, user_id, device_id, slot, operator, subscription_id, carrier_id, phone_number;

-- name: GetSimsByDeviceID :many
SELECT id, user_id, device_id, slot, operator, subscription_id, carrier_id, phone_number FROM sims WHERE device_id = $1 ORDER BY slot;

-- name: GetSimByID :one
SELECT id, user_id, device_id, slot, operator, subscription_id, carrier_id, phone_number FROM sims WHERE id = $1 LIMIT 1;

-- name: GetSimByDeviceAndSlot :one
SELECT id, user_id, device_id, slot, operator, subscription_id, carrier_id, phone_number FROM sims WHERE device_id = $1 AND slot = $2 LIMIT 1;

-- name: GetSimByUserIDAndPhoneNumber :one
SELECT id, user_id, device_id, slot, operator, subscription_id, carrier_id, phone_number FROM sims WHERE user_id = $1 AND phone_number = $2 LIMIT 1;
