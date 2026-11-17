-- name: EnqueueDispatchTask :exec
-- Постановка задачи триггером. Ожидающая задача у аккаунта уже есть — новая не
-- вставляется, а срок существующей сдвигается на «сейчас»: если она ждала повтора
-- после ошибки, пауза сбрасывается (у SMS есть срок годности). attempts не трогается.
-- Задачи running и failed под частичный индекс не попадают, поэтому рядом с ними
-- вставка проходит как обычно. traceparent перезаписывается последним триггером:
-- проход один на все триггеры, и ссылку он держит на последний.
INSERT INTO dispatch_tasks (user_id, traceparent)
VALUES ($1, $2)
ON CONFLICT (user_id) WHERE status = 'queued'
DO UPDATE SET next_attempt_at = NOW(), traceparent = EXCLUDED.traceparent;

-- name: ClaimDispatchTask :one
-- Берёт одну задачу и ставит аренду. SKIP LOCKED — два инстанса одну строку не возьмут.
-- Подходят два вида строк:
--   queued, чей срок подошёл и у чьего аккаунта нет живого прохода: второй проход
--     всё равно встал бы на pg_advisory_xact_lock и зря занял воркера и соединение;
--   running с истёкшей арендой: исполнитель упал или завис, задачу забирает другой.
-- Просроченная аренда безвредна: проход идемпотентен и сериализован локом аккаунта.
UPDATE dispatch_tasks t
SET status      = 'running',
    attempts    = t.attempts + 1,
    lease_until = NOW() + sqlc.arg(lease)::interval
WHERE t.id = (
    SELECT c.id
    FROM dispatch_tasks c
    WHERE (c.status = 'queued'
           AND c.next_attempt_at <= NOW()
           AND NOT EXISTS (
               SELECT 1 FROM dispatch_tasks r
               WHERE r.user_id = c.user_id AND r.status = 'running' AND r.lease_until > NOW()
           ))
       OR (c.status = 'running' AND c.lease_until <= NOW())
    ORDER BY c.next_attempt_at
    LIMIT 1
    FOR UPDATE OF c SKIP LOCKED
)
RETURNING t.id, t.user_id, t.attempts, t.traceparent;

-- name: CompleteDispatchTask :exec
-- Успешный проход следа не оставляет: статуса «выполнено» нет.
DELETE FROM dispatch_tasks WHERE id = $1;

-- name: FailDispatchTask :exec
-- Неудачная попытка: строка уходит в журнал (failed), на повтор ставится новая queued
-- с тем же счётчиком и отложенным сроком. Одним стейтментом — состояния «в журнал
-- записали, повтор не поставили» не существует. Если триггер уже успел поставить
-- аккаунту queued, вторая не вставляется: повтор сделает она.
WITH failed AS (
    UPDATE dispatch_tasks t
    SET status = 'failed', last_error = sqlc.arg(last_error), failed_at = NOW(), lease_until = NULL
    WHERE t.id = sqlc.arg(id) AND t.status = 'running'
    RETURNING t.user_id, t.attempts, t.traceparent
)
INSERT INTO dispatch_tasks (user_id, attempts, next_attempt_at, traceparent)
SELECT f.user_id, f.attempts, NOW() + sqlc.arg(retry_in)::interval, f.traceparent
FROM failed f
ON CONFLICT (user_id) WHERE status = 'queued' DO NOTHING;

-- name: EnqueueUndeliveredDispatchTasks :exec
INSERT INTO dispatch_tasks (user_id, traceparent)
SELECT DISTINCT d.user_id, '' FROM devices d
JOIN sms s ON s.assigned_device_id = d.id AND s.user_id = d.user_id
JOIN instances i ON i.id = d.online_instance_id
WHERE d.is_online AND d.status = 'ready' AND d.online_conn_id IS NOT NULL
 AND i.last_seen_at > NOW() - INTERVAL '45 seconds' AND s.status = 'pending'
 AND s.delivery_conn_id IS DISTINCT FROM d.online_conn_id
ON CONFLICT (user_id) WHERE status = 'queued'
DO UPDATE SET next_attempt_at = NOW();
