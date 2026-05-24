-- name: UpsertSim :one
INSERT INTO sims (device_id, slot, operator)
VALUES ($1, $2, $3)
ON CONFLICT (device_id, slot)
DO UPDATE SET operator = EXCLUDED.operator
RETURNING id, device_id, slot, operator;

-- name: GetSimsByDeviceID :many
SELECT id, device_id, slot, operator FROM sims WHERE device_id = $1 ORDER BY slot;

-- name: GetSimByID :one
SELECT id, device_id, slot, operator FROM sims WHERE id = $1 LIMIT 1;

-- name: GetSimByDeviceAndSlot :one
SELECT id, device_id, slot, operator FROM sims WHERE device_id = $1 AND slot = $2 LIMIT 1;
