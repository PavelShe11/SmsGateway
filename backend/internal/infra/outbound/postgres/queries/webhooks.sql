-- name: FindAllWebhooksByUserID :many
SELECT * FROM webhooks WHERE user_id = $1 ORDER BY created_at DESC;

-- name: CountWebhooksByUserID :one
SELECT COUNT(*) FROM webhooks WHERE user_id = $1;

-- name: CreateWebhook :one
INSERT INTO webhooks (user_id, url, events)
VALUES ($1, $2, $3)
RETURNING *;

-- name: UpdateWebhookIsActive :exec
UPDATE webhooks SET is_active = $1 WHERE id = $2 AND user_id = $3;

-- name: DeleteWebhook :exec
DELETE FROM webhooks WHERE id = $1 AND user_id = $2;

-- name: EnqueueWebhookDeliveries :exec
-- Фильтрация по подписке и по паузе — одним INSERT ... SELECT, а не выборкой и
-- циклом: сколько подписок подошло, столько строк и вставится, и промежуточного
-- состояния между "нашли" и "поставили" не существует.
INSERT INTO webhook_deliveries (webhook_id, event, payload)
SELECT id, @event::text, @payload::jsonb
FROM webhooks
WHERE user_id = @user_id AND is_active AND @event::text = ANY(events);

-- name: EnqueueSmsStatusDeliveries :exec
-- Удаление и вставка — одним data-modifying CTE, а не двумя запросами: стейтмент
-- атомарен сам по себе, явная транзакция не нужна, и состояния «старое удалили,
-- новое не вставили» не существует. DELETE видит снимок до вставки, поэтому свежую
-- строку не заденет. Удаляем, а не помечаем failed_at: failed_at означает «ретраи
-- исчерпаны», вытесненная строка не провалена, и RescheduleWebhookDelivery сбросил бы
-- пометку обратно в NULL на очередной попытке, воскресив строку.
WITH stale AS (
    DELETE FROM webhook_deliveries d
    USING webhooks w
    WHERE w.id = d.webhook_id
      AND w.user_id = @user_id
      AND d.event = 'sms:status'
      AND d.payload->>'id' = @sms_id::text
      AND d.delivered_at IS NULL
      AND d.failed_at IS NULL
)
-- Ссылки на webhooks во вставке квалифицированы: анализатор sqlc затягивает колонки
-- CTE stale (webhook_deliveries + webhooks) в область видимости основного запроса, и
-- голый user_id для него неоднозначен.
INSERT INTO webhook_deliveries (webhook_id, event, payload)
SELECT w.id, 'sms:status', @payload::jsonb
FROM webhooks w
WHERE w.user_id = @user_id AND w.is_active AND 'sms:status' = ANY(w.events);

-- name: ClaimWebhookDeliveries :many
UPDATE webhook_deliveries d
SET attempts        = d.attempts + 1,
    -- Захват = аренда на время доставки. Без сдвига срока строка остаётся видимой
    -- соседнему инстансу всё время, пока по ней идёт POST: он заберёт её повторно,
    -- отправит дубликат и досрочно израсходует бюджет ретраев. Успех перезапишет
    -- delivered_at, неудача — next_attempt_at своим бэкоффом, смерть инстанса не
    -- перезапишет ничего, и аренда истечёт сама.
    -- ponytail: минута покрывает одну доставку (requestTimeout 10s), но не полный
    -- батч из batchSize=20 медленных получателей, который tick обходит последовательно
    -- (~190s worst case) — хвост такого батча всё ещё может быть перехвачен.
    -- Продлевать аренду или разбирать батч параллельно, если это станет заметно.
    next_attempt_at = NOW() + INTERVAL '1 minute'
FROM webhooks w
WHERE w.id = d.webhook_id AND d.id IN (
    SELECT d2.id
    FROM webhook_deliveries d2
    JOIN webhooks w2 ON w2.id = d2.webhook_id
    WHERE d2.delivered_at IS NULL
      AND d2.failed_at IS NULL
      AND d2.next_attempt_at <= NOW()
      AND w2.is_active
    ORDER BY d2.next_attempt_at
    LIMIT $1
    FOR UPDATE OF d2 SKIP LOCKED
)
RETURNING d.id, d.event, d.payload, d.create_at AS occurred_at, d.attempts, w.id AS webhook_id, w.user_id, w.url;

-- name: MarkWebhookDeliveryDone :exec
UPDATE webhook_deliveries
SET delivered_at = NOW(), last_status_code = $2
WHERE id = $1;

-- name: RescheduleWebhookDelivery :exec
UPDATE webhook_deliveries
SET last_status_code = $2,
    next_attempt_at  = NOW() + sqlc.arg(retry_in)::interval,
    failed_at        = CASE WHEN sqlc.arg(give_up)::boolean THEN NOW() ELSE NULL END
WHERE id = $1;

-- name: TouchWebhookLastDelivery :exec
UPDATE webhooks
SET last_status_code = $2, last_attempt_at = NOW()
WHERE id = $1;

-- name: UpdateWebhookEvents :one
UPDATE webhooks SET events = @events::text[]
WHERE id = @id AND user_id = @user_id
RETURNING *;

-- name: EnqueueWebhookEvent :exec
SELECT enqueue_webhook_event(@owner::uuid, @kind::text, @entity_id::uuid,
    @event::text, @payload::jsonb);

-- name: ClaimWebhookPacketIDs :one
SELECT claim_webhook_packet(@max_events::integer)::uuid[] AS ids;

-- name: LoadWebhookPacket :many
SELECT d.id, d.webhook_id, d.entity_type, d.entity_id, d.event, d.payload,
       d.create_at, d.attempts, COALESCE(d.lease_token, '00000000-0000-0000-0000-000000000000'::uuid) AS token, w.user_id, w.url
FROM webhook_deliveries d JOIN webhooks w ON w.id = d.webhook_id
WHERE d.id = ANY(@ids::uuid[])
ORDER BY d.entity_type, d.entity_id, d.create_at, webhook_event_priority(d.event), d.id;

-- name: FinishWebhookGroup :one
SELECT finish_webhook_group(@webhook_id::uuid, @kind::text, @entity_id::uuid,
    @token::uuid, @ids::uuid[], @success::boolean, sqlc.narg('status')::integer,
    @delays::double precision[])::boolean AS applied;
