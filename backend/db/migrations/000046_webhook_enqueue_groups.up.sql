-- 000046_webhook_enqueue_groups.up.sql
CREATE FUNCTION enqueue_webhook_event(
    owner uuid, kind text, eid uuid, ev text, body jsonb
) RETURNS void LANGUAGE plpgsql AS $$
DECLARE hook webhooks%ROWTYPE; cancel_pair boolean;
BEGIN
    -- Включая неактивные/неподписанные вебхуки: очистка им тоже нужна.
    FOR hook IN SELECT * FROM webhooks WHERE user_id = owner
        ORDER BY webhook_group_key(id, kind, eid), id
    LOOP
        PERFORM pg_advisory_xact_lock(webhook_group_key(hook.id, kind, eid));
        SELECT * INTO hook FROM webhooks WHERE id = hook.id;
        IF NOT FOUND THEN CONTINUE; END IF;
        PERFORM normalize_webhook_group(hook.id, kind, eid);
        cancel_pair := false;
        IF ev IN ('sms:deleted', 'device:deleted') THEN
            IF ev = 'device:deleted' THEN
                SELECT EXISTS (SELECT 1 FROM webhook_deliveries
                    WHERE webhook_id = hook.id AND entity_type = kind AND entity_id = eid
                      AND event = 'device:register' AND attempts = 0 AND lease_token IS NULL
                      AND delivered_at IS NULL AND failed_at IS NULL)
                INTO cancel_pair;
            END IF;
            DELETE FROM webhook_deliveries
            WHERE webhook_id = hook.id AND entity_type = kind AND entity_id = eid
              AND delivered_at IS NULL AND failed_at IS NULL AND lease_token IS NULL
              AND (event IN ('sms:status', 'device:info_updated')
                   OR (cancel_pair AND event = 'device:register'));
            IF cancel_pair THEN CONTINUE; END IF;
        END IF;
        IF NOT hook.is_active OR NOT (ev = ANY(hook.events)) THEN
            -- Смена подписки сохраняет очередь, но новое состояние вытесняет
            -- уже неактуальное ожидающее уведомление даже без новой вставки.
            IF ev IN ('sms:status', 'device:info_updated') THEN
                DELETE FROM webhook_deliveries
                WHERE webhook_id = hook.id AND entity_type = kind AND entity_id = eid
                  AND event = ev AND delivered_at IS NULL AND failed_at IS NULL
                  AND lease_token IS NULL;
            END IF;
            CONTINUE;
        END IF;
        -- Конфликтует только ожидающая версия. Активно отправляемая не меняется.
        INSERT INTO webhook_deliveries (
            webhook_id, entity_type, entity_id, event, payload, create_at, next_attempt_at
        ) VALUES (hook.id, kind, eid, ev, body, clock_timestamp(), clock_timestamp())
        ON CONFLICT (webhook_id, event, entity_id)
          WHERE delivered_at IS NULL AND failed_at IS NULL AND lease_token IS NULL
        DO UPDATE SET id = gen_random_uuid(), payload = EXCLUDED.payload,
            create_at = EXCLUDED.create_at, next_attempt_at = EXCLUDED.next_attempt_at,
            attempts = 0, last_status_code = NULL;
    END LOOP;
END $$;
