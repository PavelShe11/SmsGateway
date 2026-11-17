ALTER TABLE devices ADD COLUMN status text NOT NULL DEFAULT 'syncing'
    CHECK (status IN ('syncing', 'ready'));
ALTER TABLE devices ADD CONSTRAINT devices_ready_requires_online
    CHECK (status <> 'ready' OR is_online);
ALTER TABLE sms ADD COLUMN delivery_conn_id uuid;
CREATE INDEX idx_sms_pending_delivery ON sms (assigned_device_id, delivery_conn_id)
    WHERE status = 'pending';

CREATE FUNCTION reset_device_readiness() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NOT NEW.is_online OR NEW.online_conn_id IS DISTINCT FROM OLD.online_conn_id
       OR NEW.user_id IS DISTINCT FROM OLD.user_id THEN
        NEW.status := 'syncing';
    END IF;
    RETURN NEW;
END;
$$;
CREATE TRIGGER reset_device_readiness BEFORE UPDATE ON devices
    FOR EACH ROW EXECUTE FUNCTION reset_device_readiness();
