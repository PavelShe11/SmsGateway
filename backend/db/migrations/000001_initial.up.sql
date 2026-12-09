CREATE EXTENSION IF NOT EXISTS pg_cron;

CREATE EXTENSION IF NOT EXISTS pg_stat_statements;

CREATE TYPE sms_direction AS ENUM (
    'outgoing',
    'incoming'
);

CREATE TABLE users (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    email varchar(255) NOT NULL,
    created_at timestamp DEFAULT now() NOT NULL,
    unbind_pending_sms_strategy text DEFAULT 'reassign'::text NOT NULL,
    balancer_strategy text DEFAULT 'least_loaded'::text NOT NULL,
    hold_degrade_to_reassign boolean DEFAULT true NOT NULL,
    CONSTRAINT users_unbind_pending_sms_strategy_valid CHECK (unbind_pending_sms_strategy IN ('reassign', 'cancel', 'hold')),
    CONSTRAINT users_balancer_strategy_valid CHECK ((balancer_strategy = ANY (ARRAY['random'::text, 'least_loaded'::text, 'round_robin'::text, 'weighted_round_robin'::text, 'smooth_weighted_round_robin'::text]))),
    CONSTRAINT users_email_key UNIQUE (email),
    CONSTRAINT users_pkey PRIMARY KEY (id)
);

CREATE TABLE otp_sessions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    code_hash varchar(255) NOT NULL,
    expires_at timestamp NOT NULL,
    created_at timestamp DEFAULT now() NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    CONSTRAINT otp_codes_pkey PRIMARY KEY (id),
    CONSTRAINT otp_codes_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE sessions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    token_hash varchar(64) NOT NULL,
    expires_at timestamp NOT NULL,
    created_at timestamp DEFAULT now() NOT NULL,
    CONSTRAINT sessions_pkey PRIMARY KEY (id),
    CONSTRAINT sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE api_keys (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    name varchar(255) NOT NULL,
    key_hash varchar(64) NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamp DEFAULT now() NOT NULL,
    last_used_at timestamptz,
    CONSTRAINT api_keys_pkey PRIMARY KEY (id),
    CONSTRAINT api_keys_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE devices (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid,
    battery integer DEFAULT 0 NOT NULL,
    is_charging boolean DEFAULT false NOT NULL,
    is_online boolean DEFAULT false NOT NULL,
    last_online_at timestamp,
    created_at timestamp DEFAULT now() NOT NULL,
    short_id varchar(8) NOT NULL,
    agent_version varchar(32),
    android_version varchar(32),
    android_id text,
    online_conn_id uuid,
    online_instance_id text,
    status text DEFAULT 'syncing'::text NOT NULL,
    CONSTRAINT devices_online_consistent CHECK ((is_online = (online_conn_id IS NOT NULL))),
    CONSTRAINT devices_ready_requires_online CHECK (((status <> 'ready'::text) OR is_online)),
    CONSTRAINT devices_status_check CHECK ((status = ANY (ARRAY['syncing'::text, 'ready'::text]))),
    CONSTRAINT devices_pkey PRIMARY KEY (id),
    CONSTRAINT devices_short_id_unique UNIQUE (short_id),
    CONSTRAINT devices_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE sims (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    device_id uuid,
    slot integer,
    operator text DEFAULT ''::text NOT NULL,
    carrier_id integer,
    phone_number text,
    CONSTRAINT sims_pkey PRIMARY KEY (id),
    CONSTRAINT sims_device_id_fkey FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE SET NULL
);

CREATE TABLE device_sessions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    device_id uuid NOT NULL,
    user_id uuid NOT NULL,
    token_hash varchar(64) NOT NULL,
    created_at timestamp DEFAULT now() NOT NULL,
    CONSTRAINT device_sessions_device_id_user_id_key UNIQUE (device_id, user_id),
    CONSTRAINT device_sessions_pkey PRIMARY KEY (id),
    CONSTRAINT device_sessions_device_id_fkey FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE,
    CONSTRAINT device_sessions_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE device_settings (
    device_id uuid NOT NULL,
    user_id uuid NOT NULL,
    name varchar(255) NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    default_sim_id uuid,
    queue_capacity integer DEFAULT 30 NOT NULL,
    balancer_weight integer DEFAULT 1 NOT NULL,
    created_at timestamp DEFAULT now() NOT NULL,
    CONSTRAINT device_settings_balancer_weight_range CHECK (((balancer_weight >= 1) AND (balancer_weight <= 100))),
    CONSTRAINT device_settings_queue_capacity_range CHECK (((queue_capacity >= 1) AND (queue_capacity <= 200))),
    CONSTRAINT device_settings_pkey PRIMARY KEY (device_id, user_id),
    CONSTRAINT device_settings_default_sim_id_fkey FOREIGN KEY (default_sim_id) REFERENCES sims(id) ON DELETE SET NULL,
    CONSTRAINT device_settings_device_id_fkey FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE,
    CONSTRAINT device_settings_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE user_device_defaults (
    user_id uuid NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    queue_capacity integer DEFAULT 30 NOT NULL,
    balancer_weight integer DEFAULT 1 NOT NULL,
    CONSTRAINT user_device_defaults_balancer_weight_range CHECK (((balancer_weight >= 1) AND (balancer_weight <= 100))),
    CONSTRAINT user_device_defaults_queue_capacity_range CHECK (((queue_capacity >= 1) AND (queue_capacity <= 200))),
    CONSTRAINT user_device_defaults_pkey PRIMARY KEY (user_id),
    CONSTRAINT user_device_defaults_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE device_binding_sessions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    expires_at timestamp NOT NULL,
    created_at timestamp DEFAULT now() NOT NULL,
    bound_device_id uuid,
    CONSTRAINT device_binding_codes_pkey PRIMARY KEY (id),
    CONSTRAINT device_binding_codes_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT device_binding_sessions_bound_device_id_fkey FOREIGN KEY (bound_device_id) REFERENCES devices(id) ON DELETE CASCADE
);

CREATE TABLE sms_statuses (
    name varchar(50) NOT NULL,
    CONSTRAINT sms_statuses_pkey PRIMARY KEY (name)
);

INSERT INTO sms_statuses (name) VALUES
    ('pending'), ('on_device'), ('canceled'), ('sent'), ('send_error'),
    ('delivered'), ('delivery_error'), ('received');

CREATE TABLE sms (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    message text NOT NULL,
    correspondent_phone_number varchar(20) NOT NULL,
    direction sms_direction NOT NULL,
    requested_device_id uuid,
    device_took_id uuid,
    created_at timestamp DEFAULT now() NOT NULL,
    updated_at timestamp DEFAULT now() NOT NULL,
    status varchar(50) NOT NULL,
    requested_sim_id uuid,
    sim_took_id uuid,
    error_message text,
    assigned_device_id uuid,
    assigned_at timestamptz,
    handed_at timestamptz,
    on_device_at timestamptz,
    sent_at timestamptz,
    status_at timestamptz,
    delivery_conn_id uuid,
    CONSTRAINT sms_status_at_required CHECK ((status_at IS NOT NULL)),
    CONSTRAINT sms_pkey PRIMARY KEY (id),
    CONSTRAINT fk_sms_status FOREIGN KEY (status) REFERENCES sms_statuses(name),
    CONSTRAINT sms_assigned_device_id_fkey FOREIGN KEY (assigned_device_id) REFERENCES devices(id) ON DELETE SET NULL,
    CONSTRAINT sms_device_id_fkey FOREIGN KEY (requested_device_id) REFERENCES devices(id) ON DELETE SET NULL,
    CONSTRAINT sms_device_took_id_fkey FOREIGN KEY (device_took_id) REFERENCES devices(id) ON DELETE SET NULL,
    CONSTRAINT sms_sim_id_fkey FOREIGN KEY (requested_sim_id) REFERENCES sims(id) ON DELETE SET NULL,
    CONSTRAINT sms_sim_took_id_fkey FOREIGN KEY (sim_took_id) REFERENCES sims(id) ON DELETE SET NULL,
    CONSTRAINT sms_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE balancer_round_robin (
    user_id uuid NOT NULL,
    last_device_id uuid,
    updated_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT balancer_round_robin_pkey PRIMARY KEY (user_id),
    CONSTRAINT balancer_round_robin_last_device_id_fkey FOREIGN KEY (last_device_id) REFERENCES devices(id) ON DELETE SET NULL,
    CONSTRAINT balancer_round_robin_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE balancer_smooth_weight (
    device_id uuid NOT NULL,
    current_weight integer DEFAULT 0 NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT balancer_smooth_weight_pkey PRIMARY KEY (device_id),
    CONSTRAINT balancer_smooth_weight_device_id_fkey FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE
);

CREATE TABLE balancer_native_weight (
    user_id uuid NOT NULL,
    last_device_id uuid,
    current_count integer DEFAULT 0 NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT balancer_native_weight_pkey PRIMARY KEY (user_id),
    CONSTRAINT balancer_native_weight_last_device_id_fkey FOREIGN KEY (last_device_id) REFERENCES devices(id) ON DELETE SET NULL,
    CONSTRAINT balancer_native_weight_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE instances (
    id text NOT NULL,
    last_seen_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT instances_pkey PRIMARY KEY (id)
);

CREATE TABLE dispatch_tasks (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    status text DEFAULT 'queued'::text NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    next_attempt_at timestamptz DEFAULT now() NOT NULL,
    lease_until timestamptz,
    last_error text,
    created_at timestamptz DEFAULT now() NOT NULL,
    failed_at timestamptz,
    traceparent text,
    CONSTRAINT dispatch_tasks_status_check CHECK ((status = ANY (ARRAY['queued'::text, 'running'::text, 'failed'::text]))),
    CONSTRAINT dispatch_tasks_pkey PRIMARY KEY (id),
    CONSTRAINT dispatch_tasks_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE webhooks (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    url text NOT NULL,
    events text[] NOT NULL,
    is_active boolean DEFAULT true NOT NULL,
    last_status_code integer,
    last_attempt_at timestamptz,
    created_at timestamptz DEFAULT now() NOT NULL,
    CONSTRAINT webhooks_pkey PRIMARY KEY (id),
    CONSTRAINT webhooks_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE TABLE webhook_deliveries (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    webhook_id uuid NOT NULL,
    event text NOT NULL,
    payload jsonb NOT NULL,
    create_at timestamptz DEFAULT clock_timestamp() NOT NULL,
    attempts integer DEFAULT 0 NOT NULL,
    next_attempt_at timestamptz DEFAULT now() NOT NULL,
    delivered_at timestamptz,
    failed_at timestamptz,
    last_status_code integer,
    entity_type text NOT NULL,
    entity_id uuid NOT NULL,
    lease_token uuid,
    CONSTRAINT webhook_entity_type_check CHECK ((entity_type = ANY (ARRAY['sms'::text, 'device'::text]))),
    CONSTRAINT webhook_deliveries_pkey PRIMARY KEY (id),
    CONSTRAINT webhook_deliveries_webhook_id_fkey FOREIGN KEY (webhook_id) REFERENCES webhooks(id) ON DELETE CASCADE
);

CREATE FUNCTION claim_webhook_packet(max_events integer) RETURNS uuid[]
    LANGUAGE plpgsql
    AS $$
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

CREATE FUNCTION emit_user_event(kind text, uid uuid, data text DEFAULT NULL::text) RETURNS void
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF uid IS NULL THEN
        RETURN;
    END IF;
    PERFORM pg_notify('user_event',
        jsonb_strip_nulls(jsonb_build_object('kind', kind, 'user_id', uid, 'data', data))::text);
END;
$$;

CREATE FUNCTION enqueue_webhook_event(owner uuid, kind text, eid uuid, ev text, body jsonb) RETURNS void
    LANGUAGE plpgsql
    AS $$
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

CREATE FUNCTION ensure_sms_status_at() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    NEW.status_at := COALESCE(NEW.status_at, NOW());
    RETURN NEW;
END;
$$;

CREATE FUNCTION finish_webhook_group(w uuid, kind text, eid uuid, token uuid, ids uuid[], ok boolean, http_code integer, delays double precision[]) RETURNS boolean
    LANGUAGE plpgsql
    AS $$
DECLARE ts timestamptz := clock_timestamp(); n integer; i integer;
BEGIN
    IF cardinality(ids) = 0 OR cardinality(ids) <> cardinality(delays) THEN
        RAISE EXCEPTION 'invalid webhook result arrays';
    END IF;
    PERFORM pg_advisory_xact_lock(webhook_group_key(w, kind, eid));
    SELECT count(*) INTO n FROM webhook_deliveries
    WHERE id = ANY(ids) AND webhook_id = w AND entity_type = kind AND entity_id = eid
      AND lease_token = token AND delivered_at IS NULL AND failed_at IS NULL;
    IF n <> cardinality(ids) THEN RETURN false; END IF;
    IF ok THEN
        UPDATE webhook_deliveries SET delivered_at = ts, lease_token = NULL,
            last_status_code = http_code WHERE id = ANY(ids);
    ELSE
        -- Сначала удаление вытесненной версии, затем снятие её токена:
        -- иначе частичный уникальный индекс увидит две ожидающие записи.
        DELETE FROM webhook_deliveries old
        WHERE old.id = ANY(ids) AND EXISTS (
            SELECT 1 FROM webhook_deliveries newer
            WHERE newer.webhook_id = w AND newer.entity_type = kind AND newer.entity_id = eid
              AND (newer.event = old.event OR
                   (old.event IN ('sms:status', 'device:info_updated')
                    AND newer.event IN ('sms:deleted', 'device:deleted')))
              AND newer.delivered_at IS NULL
              AND newer.failed_at IS NULL AND newer.lease_token IS NULL);
        FOR i IN 1..cardinality(ids) LOOP
            UPDATE webhook_deliveries SET lease_token = NULL, last_status_code = http_code,
                failed_at = CASE WHEN attempts >= 5 THEN ts ELSE NULL END,
                next_attempt_at = ts + make_interval(secs => delays[i])
            WHERE id = ids[i] AND lease_token = token;
        END LOOP;
    END IF;
    RETURN true;
END $$;

CREATE FUNCTION normalize_webhook_group(w uuid, t text, e uuid) RETURNS void
    LANGUAGE plpgsql
    AS $$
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

CREATE FUNCTION notify_binding_bound() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM emit_user_event('bound:' || NEW.id::text, NEW.user_id,
        jsonb_build_object('deviceId', NEW.bound_device_id)::text);
    RETURN NULL;
END;
$$;

CREATE FUNCTION notify_sim_user_event() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    did uuid;
BEGIN
    IF TG_OP = 'DELETE' THEN
        did := OLD.device_id;
    ELSE
        did := NEW.device_id;
    END IF;
    PERFORM emit_user_event('device', (SELECT user_id FROM devices WHERE id = did));
    RETURN NULL;
END;
$$;

CREATE FUNCTION notify_unbind_strategy_event() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    PERFORM emit_user_event('device', NEW.id);
    RETURN NULL;
END;
$$;

CREATE FUNCTION notify_user_event() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        PERFORM emit_user_event(TG_ARGV[0], OLD.user_id);
        RETURN NULL;
    END IF;
    PERFORM emit_user_event(TG_ARGV[0], NEW.user_id);
    IF TG_OP = 'UPDATE' THEN
        IF OLD.user_id IS DISTINCT FROM NEW.user_id THEN
            PERFORM emit_user_event(TG_ARGV[0], OLD.user_id);
        END IF;
    END IF;
    RETURN NULL;
END;
$$;

CREATE FUNCTION reset_device_readiness() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    IF NOT NEW.is_online OR NEW.online_conn_id IS DISTINCT FROM OLD.online_conn_id
       OR NEW.user_id IS DISTINCT FROM OLD.user_id THEN
        NEW.status := 'syncing';
    END IF;
    RETURN NEW;
END;
$$;

CREATE FUNCTION webhook_event_priority(e text) RETURNS integer
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    AS $$
    SELECT CASE e
      WHEN 'sms:created' THEN 1 WHEN 'sms:received' THEN 1
      WHEN 'sms:status' THEN 2 WHEN 'sms:deleted' THEN 3
      WHEN 'device:register' THEN 1 WHEN 'device:info_updated' THEN 2
      WHEN 'device:deleted' THEN 3 ELSE 100 END
$$;

CREATE FUNCTION webhook_group_key(w uuid, t text, e uuid) RETURNS bigint
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE
    AS $$
    SELECT hashtextextended('webhook|' || w::text || '|' || t || '|' || e::text, 0)
$$;

CREATE UNIQUE INDEX idx_api_keys_key_hash ON api_keys USING btree (key_hash);

CREATE INDEX idx_api_keys_user_id ON api_keys USING btree (user_id);

CREATE INDEX idx_device_binding_sessions_expires_at ON device_binding_sessions USING btree (expires_at);

CREATE INDEX idx_device_binding_sessions_user_id ON device_binding_sessions USING btree (user_id);

CREATE UNIQUE INDEX idx_device_sessions_token_hash ON device_sessions USING btree (token_hash);

CREATE UNIQUE INDEX idx_devices_android_id ON devices USING btree (android_id) WHERE ((android_id IS NOT NULL) AND (android_id <> '9774d56d682e549c'::text));

CREATE INDEX idx_devices_user_id ON devices USING btree (user_id);

CREATE INDEX idx_dispatch_tasks_queued_due ON dispatch_tasks USING btree (next_attempt_at) WHERE (status = 'queued'::text);

CREATE UNIQUE INDEX idx_dispatch_tasks_queued_user ON dispatch_tasks USING btree (user_id) WHERE (status = 'queued'::text);

CREATE INDEX idx_dispatch_tasks_running_user ON dispatch_tasks USING btree (user_id) WHERE (status = 'running'::text);

CREATE INDEX idx_otp_sessions_user_id ON otp_sessions USING btree (user_id, expires_at);

CREATE INDEX idx_sessions_expires_at ON sessions USING btree (expires_at);

CREATE UNIQUE INDEX idx_sessions_token_hash ON sessions USING btree (token_hash);

CREATE INDEX idx_sims_device_id ON sims USING btree (device_id);

CREATE UNIQUE INDEX idx_sims_device_id_slot ON sims USING btree (device_id, slot) WHERE (phone_number IS NULL);

CREATE UNIQUE INDEX idx_sims_phone_number ON sims USING btree (phone_number) WHERE (phone_number IS NOT NULL);

CREATE INDEX idx_sms_assigned_device_id_status ON sms USING btree (assigned_device_id, status) WHERE (assigned_device_id IS NOT NULL);

CREATE INDEX idx_sms_backlog ON sms USING btree (requested_device_id) WHERE ((assigned_device_id IS NULL) AND ((status)::text = 'pending'::text));

CREATE INDEX idx_sms_incoming_user_created ON sms USING btree (user_id, created_at) WHERE (direction = 'incoming'::sms_direction);

CREATE INDEX idx_sms_out_user_created ON sms USING btree (user_id, created_at) WHERE (direction = 'outgoing'::sms_direction);

CREATE INDEX idx_sms_out_user_on_device ON sms USING btree (user_id, on_device_at) WHERE ((direction = 'outgoing'::sms_direction) AND (on_device_at IS NOT NULL));

CREATE INDEX idx_sms_out_user_sent ON sms USING btree (user_id, sent_at) WHERE ((direction = 'outgoing'::sms_direction) AND (sent_at IS NOT NULL));

CREATE INDEX idx_sms_out_user_status ON sms USING btree (user_id, status) WHERE (direction = 'outgoing'::sms_direction);

CREATE INDEX idx_sms_out_user_updated ON sms USING btree (user_id, updated_at) INCLUDE (status) WHERE (direction = 'outgoing'::sms_direction);

CREATE INDEX idx_sms_outgoing_counters ON sms USING btree (user_id) INCLUDE (status, created_at, on_device_at, sent_at, updated_at) WHERE (direction = 'outgoing'::sms_direction);

CREATE INDEX idx_sms_pending_delivery ON sms USING btree (assigned_device_id, delivery_conn_id) WHERE ((status)::text = 'pending'::text);

CREATE INDEX idx_sms_pending_queue ON sms USING btree (user_id, created_at, id) WHERE ((direction = 'outgoing'::sms_direction) AND ((status)::text = 'pending'::text));

CREATE INDEX idx_sms_user_id_created_at ON sms USING btree (user_id, created_at DESC);

CREATE INDEX idx_sms_user_status_at ON sms USING btree (user_id, status_at DESC NULLS LAST, id);

CREATE INDEX idx_webhook_deliveries_pending ON webhook_deliveries USING btree (next_attempt_at) WHERE ((delivered_at IS NULL) AND (failed_at IS NULL));

CREATE INDEX idx_webhooks_user_id ON webhooks USING btree (user_id);

CREATE UNIQUE INDEX idx_webhooks_user_url ON webhooks USING btree (user_id, url);

CREATE INDEX webhook_deliveries_group_order ON webhook_deliveries USING btree (webhook_id, entity_type, entity_id, create_at, webhook_event_priority(event), id) INCLUDE (next_attempt_at, lease_token, attempts, event) WHERE ((delivered_at IS NULL) AND (failed_at IS NULL));

CREATE UNIQUE INDEX webhook_deliveries_waiting_unique ON webhook_deliveries USING btree (webhook_id, event, entity_id) WHERE ((delivered_at IS NULL) AND (failed_at IS NULL) AND (lease_token IS NULL));

CREATE TRIGGER api_keys_user_event AFTER INSERT OR DELETE OR UPDATE ON api_keys FOR EACH ROW EXECUTE FUNCTION notify_user_event('api_key');

CREATE TRIGGER device_binding_sessions_bound AFTER UPDATE OF bound_device_id ON device_binding_sessions FOR EACH ROW WHEN (((old.bound_device_id IS NULL) AND (new.bound_device_id IS NOT NULL))) EXECUTE FUNCTION notify_binding_bound();

CREATE TRIGGER device_settings_user_event AFTER INSERT OR DELETE OR UPDATE ON device_settings FOR EACH ROW EXECUTE FUNCTION notify_user_event('device');

CREATE TRIGGER devices_user_event AFTER INSERT OR DELETE OR UPDATE ON devices FOR EACH ROW EXECUTE FUNCTION notify_user_event('device');

CREATE TRIGGER ensure_sms_status_at BEFORE INSERT OR UPDATE ON sms FOR EACH ROW EXECUTE FUNCTION ensure_sms_status_at();

CREATE TRIGGER reset_device_readiness BEFORE UPDATE ON devices FOR EACH ROW EXECUTE FUNCTION reset_device_readiness();

CREATE TRIGGER sims_user_event AFTER INSERT OR DELETE OR UPDATE ON sims FOR EACH ROW EXECUTE FUNCTION notify_sim_user_event();

CREATE TRIGGER sms_user_event AFTER INSERT OR DELETE OR UPDATE ON sms FOR EACH ROW EXECUTE FUNCTION notify_user_event('sms');

CREATE TRIGGER user_device_defaults_user_event AFTER INSERT OR DELETE OR UPDATE ON user_device_defaults FOR EACH ROW EXECUTE FUNCTION notify_user_event('device');

CREATE TRIGGER users_unbind_strategy_event AFTER UPDATE OF unbind_pending_sms_strategy ON users FOR EACH ROW WHEN ((old.unbind_pending_sms_strategy IS DISTINCT FROM new.unbind_pending_sms_strategy)) EXECUTE FUNCTION notify_unbind_strategy_event();

CREATE TRIGGER webhooks_user_event AFTER INSERT OR DELETE OR UPDATE ON webhooks FOR EACH ROW EXECUTE FUNCTION notify_user_event('webhook');
