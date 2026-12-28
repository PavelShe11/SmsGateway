BEGIN;
CREATE TABLE user_device_defaults (
    user_id uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    is_active boolean NOT NULL DEFAULT true,
    queue_capacity integer NOT NULL DEFAULT 30,
    balancer_weight integer NOT NULL DEFAULT 1,
    CONSTRAINT user_device_defaults_queue_capacity_range
        CHECK (queue_capacity BETWEEN 1 AND 200),
    CONSTRAINT user_device_defaults_balancer_weight_range
        CHECK (balancer_weight BETWEEN 1 AND 100)
);

INSERT INTO user_device_defaults (user_id, is_active, queue_capacity, balancer_weight)
SELECT id, device_default_is_active, device_default_queue_capacity,
       device_default_balancer_weight
FROM users;

DROP TRIGGER users_device_settings_event ON users;
CREATE TRIGGER users_unbind_strategy_event
AFTER UPDATE OF unbind_pending_sms_strategy ON users
FOR EACH ROW WHEN (
    OLD.unbind_pending_sms_strategy IS DISTINCT FROM NEW.unbind_pending_sms_strategy
)
EXECUTE FUNCTION notify_unbind_strategy_event();

CREATE TRIGGER user_device_defaults_user_event
AFTER INSERT OR DELETE OR UPDATE ON user_device_defaults
FOR EACH ROW EXECUTE FUNCTION notify_user_event('device');

ALTER TABLE users
    DROP COLUMN device_default_is_active,
    DROP COLUMN device_default_queue_capacity,
    DROP COLUMN device_default_balancer_weight;
COMMIT;
