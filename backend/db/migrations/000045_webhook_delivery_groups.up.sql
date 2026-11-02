-- 000045_webhook_delivery_groups.up.sql
-- Развёртывание с остановленными старыми воркерами: старый бинарник
-- не понимает новое имя колонки и lease_token.
ALTER TABLE webhook_deliveries RENAME COLUMN occurred_at TO create_at;
ALTER TABLE webhook_deliveries ALTER COLUMN create_at SET DEFAULT clock_timestamp();
ALTER TABLE webhook_deliveries ADD COLUMN entity_type text;
ALTER TABLE webhook_deliveries ADD COLUMN entity_id uuid;
ALTER TABLE webhook_deliveries ADD COLUMN lease_token uuid;
UPDATE webhook_deliveries
SET entity_type = split_part(event, ':', 1),
    entity_id = COALESCE(payload->>'id', payload->>'device_id')::uuid,
    event = CASE WHEN event = 'device:delete' THEN 'device:deleted' ELSE event END;
ALTER TABLE webhook_deliveries ALTER COLUMN entity_type SET NOT NULL;
ALTER TABLE webhook_deliveries ALTER COLUMN entity_id SET NOT NULL;
ALTER TABLE webhook_deliveries ADD CONSTRAINT webhook_entity_type_check
    CHECK (entity_type IN ('sms', 'device'));
UPDATE webhooks SET events = array_replace(events, 'device:delete', 'device:deleted');

-- Сохраняются только разрешённые ключи. SIM-поля уже имеют нужный формат.
UPDATE webhook_deliveries d SET payload =
    CASE WHEN entity_type = 'sms' THEN
        payload - 'message' - 'correspondent_phone_number'
    ELSE jsonb_build_object(
        'device_id', entity_id, 'short_id', payload->'short_id',
        'name', payload->'name',
        'default_sim', COALESCE(payload->'default_sim', payload->'default_sim_id', 'null'::jsonb),
        'sim_list', COALESCE(payload->'sim_list', '[]'::jsonb),
        'agent_version', payload->'agent_version',
        'android_version', payload->'android_version') END;

-- Старые отправители остановлены; уже израсходованные попытки не обнуляются.
UPDATE webhook_deliveries SET failed_at = clock_timestamp()
WHERE delivered_at IS NULL AND failed_at IS NULL AND attempts >= 5;
WITH ranked AS (
    SELECT id, row_number() OVER (
        PARTITION BY webhook_id, event, entity_id
        ORDER BY create_at DESC, id DESC) AS n
    FROM webhook_deliveries
    WHERE delivered_at IS NULL AND failed_at IS NULL
)
DELETE FROM webhook_deliveries d USING ranked r WHERE d.id = r.id AND r.n > 1;

CREATE FUNCTION webhook_event_priority(e text) RETURNS integer
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT CASE e
      WHEN 'sms:created' THEN 1 WHEN 'sms:received' THEN 1
      WHEN 'sms:status' THEN 2 WHEN 'sms:deleted' THEN 3
      WHEN 'device:register' THEN 1 WHEN 'device:info_updated' THEN 2
      WHEN 'device:deleted' THEN 3 ELSE 100 END
$$;
CREATE FUNCTION webhook_group_key(w uuid, t text, e uuid) RETURNS bigint
LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
    SELECT hashtextextended('webhook|' || w::text || '|' || t || '|' || e::text, 0)
$$;
CREATE UNIQUE INDEX webhook_deliveries_waiting_unique
ON webhook_deliveries(webhook_id, event, entity_id)
WHERE delivered_at IS NULL AND failed_at IS NULL AND lease_token IS NULL;
CREATE INDEX webhook_deliveries_group_order
ON webhook_deliveries(webhook_id, entity_type, entity_id,
    create_at, webhook_event_priority(event), id)
INCLUDE (next_attempt_at, lease_token, attempts, event)
WHERE delivered_at IS NULL AND failed_at IS NULL;
-- Существующий частичный индекс next_attempt_at сохраняется.

-- Дописать в 000045_webhook_delivery_groups.up.sql.
-- Вызывающий уже держит advisory-блокировку группы.
CREATE FUNCTION normalize_webhook_group(w uuid, t text, e uuid) RETURNS void
LANGUAGE plpgsql AS $$
DECLARE ts timestamptz := clock_timestamp();
BEGIN
    -- Не снимать ещё действующую аренду; новая ожидающая запись допустима.
    DELETE FROM webhook_deliveries old
    WHERE old.webhook_id = w AND old.entity_type = t AND old.entity_id = e
      AND old.delivered_at IS NULL AND old.failed_at IS NULL
      AND old.lease_token IS NOT NULL AND old.next_attempt_at <= ts
      AND EXISTS (
        SELECT 1 FROM webhook_deliveries newer
        WHERE newer.webhook_id = w AND newer.entity_type = t AND newer.entity_id = e
          AND newer.event = old.event AND newer.lease_token IS NULL
          AND newer.delivered_at IS NULL AND newer.failed_at IS NULL);
    -- После окончания аренды обновление больше не защищено от отмены удалением.
    DELETE FROM webhook_deliveries old
    WHERE old.webhook_id = w AND old.entity_type = t AND old.entity_id = e
      AND old.event IN ('sms:status', 'device:info_updated')
      AND old.delivered_at IS NULL AND old.failed_at IS NULL
      AND old.lease_token IS NOT NULL AND old.next_attempt_at <= ts
      AND EXISTS (SELECT 1 FROM webhook_deliveries deletion
          WHERE deletion.webhook_id = w AND deletion.entity_type = t AND deletion.entity_id = e
            AND deletion.event IN ('sms:deleted', 'device:deleted')
            AND deletion.delivered_at IS NULL AND deletion.failed_at IS NULL);
    UPDATE webhook_deliveries SET failed_at = ts, lease_token = NULL
    WHERE webhook_id = w AND entity_type = t AND entity_id = e
      AND delivered_at IS NULL AND failed_at IS NULL AND attempts >= 5
      AND (lease_token IS NULL OR next_attempt_at <= ts);
    -- После удаления вытесненных версий уникальность ожидающих не нарушается.
    UPDATE webhook_deliveries SET lease_token = NULL
    WHERE webhook_id = w AND entity_type = t AND entity_id = e
      AND delivered_at IS NULL AND failed_at IS NULL
      AND lease_token IS NOT NULL AND next_attempt_at <= ts;
END $$;
