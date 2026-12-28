BEGIN;
ALTER TABLE users
    ADD COLUMN device_default_is_active boolean NOT NULL DEFAULT true,
    ADD COLUMN device_default_queue_capacity integer NOT NULL DEFAULT 30
        CHECK (device_default_queue_capacity BETWEEN 1 AND 200),
    ADD COLUMN device_default_balancer_weight integer NOT NULL DEFAULT 1
        CHECK (device_default_balancer_weight BETWEEN 1 AND 100);

UPDATE users AS u
SET device_default_is_active = d.is_active,
    device_default_queue_capacity = d.queue_capacity,
    device_default_balancer_weight = d.balancer_weight
FROM user_device_defaults AS d
WHERE u.id = d.user_id;

DROP TABLE user_device_defaults;

DROP TRIGGER users_unbind_strategy_event ON users;
CREATE TRIGGER users_device_settings_event
AFTER UPDATE OF unbind_pending_sms_strategy, device_default_is_active,
    device_default_queue_capacity, device_default_balancer_weight ON users
FOR EACH ROW WHEN (
    OLD.unbind_pending_sms_strategy IS DISTINCT FROM NEW.unbind_pending_sms_strategy
    OR OLD.device_default_is_active IS DISTINCT FROM NEW.device_default_is_active
    OR OLD.device_default_queue_capacity IS DISTINCT FROM NEW.device_default_queue_capacity
    OR OLD.device_default_balancer_weight IS DISTINCT FROM NEW.device_default_balancer_weight
)
EXECUTE FUNCTION notify_unbind_strategy_event();

COMMIT;
