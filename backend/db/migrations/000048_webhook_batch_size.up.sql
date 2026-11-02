CREATE OR REPLACE FUNCTION claim_webhook_packet(max_events integer) RETURNS uuid[]
LANGUAGE plpgsql AS $$
DECLARE candidate record; item webhook_deliveries%ROWTYPE;
    chosen uuid[] := ARRAY[]::uuid[]; part uuid[];
    target uuid := NULL; token uuid := gen_random_uuid();
    ts timestamptz; n integer := GREATEST(max_events, 1);
BEGIN
    -- Ограниченная выборка голов: без DISTINCT/GROUP BY всей истории.
    -- id — только стабильный третий ключ при полном совпадении времени/приоритета.
    FOR candidate IN
        SELECT d.webhook_id, d.entity_type, d.entity_id,
               webhook_group_key(d.webhook_id, d.entity_type, d.entity_id) AS lock_key
        FROM webhook_deliveries d JOIN webhooks w ON w.id = d.webhook_id
        WHERE w.is_active AND d.delivered_at IS NULL AND d.failed_at IS NULL
          AND d.next_attempt_at <= statement_timestamp()
          AND NOT EXISTS (
            SELECT 1 FROM webhook_deliveries earlier
            WHERE earlier.webhook_id = d.webhook_id AND earlier.entity_type = d.entity_type
              AND earlier.entity_id = d.entity_id
              AND earlier.delivered_at IS NULL AND earlier.failed_at IS NULL
              AND (earlier.create_at, webhook_event_priority(earlier.event), earlier.id)
                < (d.create_at, webhook_event_priority(d.event), d.id))
        ORDER BY d.next_attempt_at, d.create_at, d.id LIMIT 128
    LOOP
        -- Неблокирующий try-lock исключает ожидание и циклическое ожидание
        -- между воркерами даже при порядке кандидатов по готовности.
        IF target IS NOT NULL AND candidate.webhook_id <> target THEN CONTINUE; END IF;
        IF NOT pg_try_advisory_xact_lock(candidate.lock_key) THEN CONTINUE; END IF;
        -- Новые команды после блокировки получают свежий READ COMMITTED snapshot.
        PERFORM normalize_webhook_group(candidate.webhook_id, candidate.entity_type, candidate.entity_id);
        ts := clock_timestamp();
        IF NOT EXISTS (SELECT 1 FROM webhooks WHERE id = candidate.webhook_id AND is_active)
            OR EXISTS (SELECT 1 FROM webhook_deliveries
                WHERE webhook_id = candidate.webhook_id AND entity_type = candidate.entity_type
                  AND entity_id = candidate.entity_id AND delivered_at IS NULL AND failed_at IS NULL
                  AND lease_token IS NOT NULL AND next_attempt_at > ts)
        THEN CONTINUE; END IF;
        part := ARRAY[]::uuid[];
        -- Дополнительная строка показывает, помещается ли группа целиком.
        FOR item IN SELECT * FROM webhook_deliveries
            WHERE webhook_id = candidate.webhook_id AND entity_type = candidate.entity_type
              AND entity_id = candidate.entity_id AND delivered_at IS NULL AND failed_at IS NULL
            ORDER BY create_at, webhook_event_priority(event), id LIMIT (n::bigint + 1)
        LOOP
            EXIT WHEN item.next_attempt_at > ts;
            part := array_append(part, item.id);
        END LOOP;
        IF cardinality(part) = 0 THEN CONTINUE; END IF;
        IF cardinality(chosen) = 0 THEN
            chosen := part[1:n]; target := candidate.webhook_id;
        ELSIF cardinality(part) <= n - cardinality(chosen) THEN
            chosen := chosen || part;
        ELSE
            -- Останавливаемся, не пропускаем старую группу ради более новых.
            EXIT;
        END IF;
        EXIT WHEN cardinality(chosen) >= n;
    END LOOP;
    UPDATE webhook_deliveries SET lease_token = token, attempts = attempts + 1,
        next_attempt_at = clock_timestamp() + interval '1 minute'
    WHERE id = ANY(chosen);
    RETURN chosen;
END $$;

