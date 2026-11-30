-- name: UpsertSimByPhoneNumber :one
-- SIM с известным номером — identity глобальная (только phone_number, без привязки к
-- аккаунту). Проверка "не принадлежит ли этот номер СЕЙЧАС другому аккаунту" происходит
-- в Go до вызова этого запроса (DeviceService.syncSims, см. Task 3) — сюда долетают
-- только уже разрешённые (тот же аккаунт либо SIM ничья) апдейты позиции.
INSERT INTO sims (device_id, slot, operator, carrier_id, phone_number)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (phone_number) WHERE phone_number IS NOT NULL
DO UPDATE SET device_id = EXCLUDED.device_id, slot = EXCLUDED.slot,
              operator = EXCLUDED.operator, carrier_id = EXCLUDED.carrier_id
RETURNING id, device_id, slot, operator, carrier_id, phone_number;

-- name: UpsertSimByPosition :one
-- SIM без известного номера — нет глобального ключа идентичности, работаем по позиции.
INSERT INTO sims (device_id, slot, operator, carrier_id, phone_number)
VALUES ($1, $2, $3, $4, NULL)
ON CONFLICT (device_id, slot) WHERE phone_number IS NULL
DO UPDATE SET operator = EXCLUDED.operator, carrier_id = EXCLUDED.carrier_id
RETURNING id, device_id, slot, operator, carrier_id, phone_number;

-- name: GetSimsByDeviceID :many
SELECT id, device_id, slot, operator, carrier_id, phone_number FROM sims WHERE device_id = $1 ORDER BY slot;

-- name: GetSimsByDeviceIDs :many
-- Батч-версия GetSimsByDeviceID — один запрос на список устройств вместо N+1
-- (используется при сборке sim_list для панельного списка устройств).
SELECT id, device_id, slot, operator, carrier_id, phone_number FROM sims
WHERE device_id = ANY(@device_ids::uuid[])
ORDER BY device_id, slot;

-- name: GetSimByID :one
SELECT id, device_id, slot, operator, carrier_id, phone_number FROM sims WHERE id = $1 LIMIT 1;

-- name: GetSimByDeviceAndSlot :one
SELECT id, device_id, slot, operator, carrier_id, phone_number FROM sims WHERE device_id = $1 AND slot = $2 LIMIT 1;

-- name: GetSimByPhoneNumber :one
-- Голый глобальный поиск без проверки владения — нужен для claim/reject-решения в Task 3.
-- Владение для авторизации проверяется отдельно, через JOIN на devices (см. Task 5).
SELECT id, device_id, slot, operator, carrier_id, phone_number FROM sims WHERE phone_number = $1 LIMIT 1;

-- name: ReleaseSim :execrows
-- CAS: снимает device_id только если он всё ещё равен ожидаемому — если SIM уже успела
-- переехать на другое устройство параллельным heartbeat, 0 affected rows, вызывающий код
-- ничего больше не делает (см. DeviceService.releaseSim).
UPDATE sims SET device_id = NULL WHERE id = $1 AND device_id = $2;

-- name: DeleteSim :exec
DELETE FROM sims WHERE id = $1;

-- name: GetSimByUserIDAndPhoneNumber :one
-- Владение больше не хранится в sims (см. Task 1) — тот же результат получаем JOIN'ом
-- через устройство, на котором SIM сейчас физически находится. Если устройство отвязано
-- (его user_id NULL) или SIM ничья (device_id IS NULL) — JOIN не находит строку, для
-- вызывающего кода это неотличимо от "SIM не найдена", как и было раньше.
SELECT sims.id, sims.device_id, sims.slot, sims.operator, sims.carrier_id, sims.phone_number
FROM sims
JOIN devices ON devices.id = sims.device_id
WHERE devices.user_id = $1 AND sims.phone_number = $2
LIMIT 1;
