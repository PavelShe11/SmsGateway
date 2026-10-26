DROP TRIGGER device_binding_sessions_bound ON device_binding_sessions;
DROP FUNCTION notify_binding_bound();
DROP INDEX idx_device_binding_sessions_expires_at;
ALTER TABLE device_binding_sessions DROP COLUMN bound_device_id;
