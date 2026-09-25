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

-- name: ClaimWebhookDeliveries :many
UPDATE webhook_deliveries d
SET attempts = d.attempts + 1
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
RETURNING d.id, d.event, d.payload, d.occurred_at, d.attempts, w.id AS webhook_id, w.user_id, w.url;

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
