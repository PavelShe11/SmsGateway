ALTER TABLE device_binding_sessions
    ADD COLUMN bound_device_id UUID REFERENCES devices(id) ON DELETE CASCADE;

-- Под cron-очистку из InitPgCron.
CREATE INDEX idx_device_binding_sessions_expires_at ON device_binding_sessions(expires_at);

-- Реагирует только на переход NULL -> устройство. Вид события несёт id сессии, поэтому
-- получает его ровно тот диалог, что открыл эту сессию; payload — {"deviceId": "..."}.
CREATE FUNCTION notify_binding_bound() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM emit_user_event('bound:' || NEW.id::text, NEW.user_id,
        jsonb_build_object('deviceId', NEW.bound_device_id)::text);
    RETURN NULL;
END;
$$;

CREATE TRIGGER device_binding_sessions_bound
    AFTER UPDATE OF bound_device_id ON device_binding_sessions
    FOR EACH ROW
    WHEN (OLD.bound_device_id IS NULL AND NEW.bound_device_id IS NOT NULL)
    EXECUTE FUNCTION notify_binding_bound();
