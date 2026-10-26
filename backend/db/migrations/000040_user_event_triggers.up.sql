-- Единственный источник уведомлений панели. Формат payload совпадает с
-- postgres.UserEventPayload: {"kind": "...", "user_id": "...", "data": "..."}.
-- Пустой data в JSON не попадает, а user_id IS NULL (отвязанное устройство) пропускается.
CREATE FUNCTION emit_user_event(kind text, uid uuid, data text DEFAULT NULL) RETURNS void
LANGUAGE plpgsql AS $$
BEGIN
    IF uid IS NULL THEN
        RETURN;
    END IF;
    PERFORM pg_notify('user_event',
        jsonb_strip_nulls(jsonb_build_object('kind', kind, 'user_id', uid, 'data', data))::text);
END;
$$;

-- Для таблиц с колонкой user_id. Вид события — аргумент триггера.
-- При смене владельца (devices.user_id) уведомляются оба: старому нужно убрать устройство из списка.
CREATE FUNCTION notify_user_event() RETURNS trigger
LANGUAGE plpgsql AS $$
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

-- sims не хранит user_id: владелец — у устройства. При каскадном удалении устройства
-- строки devices уже нет, подзапрос вернёт NULL, и событие пропустится: его всё равно
-- отправил триггер самого devices.
CREATE FUNCTION notify_sim_user_event() RETURNS trigger
LANGUAGE plpgsql AS $$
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

CREATE TRIGGER sms_user_event AFTER INSERT OR UPDATE OR DELETE ON sms
    FOR EACH ROW EXECUTE FUNCTION notify_user_event('sms');
CREATE TRIGGER devices_user_event AFTER INSERT OR UPDATE OR DELETE ON devices
    FOR EACH ROW EXECUTE FUNCTION notify_user_event('device');
CREATE TRIGGER device_settings_user_event AFTER INSERT OR UPDATE OR DELETE ON device_settings
    FOR EACH ROW EXECUTE FUNCTION notify_user_event('device');
CREATE TRIGGER user_device_defaults_user_event AFTER INSERT OR UPDATE OR DELETE ON user_device_defaults
    FOR EACH ROW EXECUTE FUNCTION notify_user_event('device');
CREATE TRIGGER sims_user_event AFTER INSERT OR UPDATE OR DELETE ON sims
    FOR EACH ROW EXECUTE FUNCTION notify_sim_user_event();
CREATE TRIGGER api_keys_user_event AFTER INSERT OR UPDATE OR DELETE ON api_keys
    FOR EACH ROW EXECUTE FUNCTION notify_user_event('api_key');
CREATE TRIGGER webhooks_user_event AFTER INSERT OR UPDATE OR DELETE ON webhooks
    FOR EACH ROW EXECUTE FUNCTION notify_user_event('webhook');
