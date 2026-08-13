ALTER TABLE users DROP COLUMN unbind_pending_sms_strategy;

DROP INDEX idx_devices_android_id;
ALTER TABLE devices ADD COLUMN token_hash VARCHAR(64);
UPDATE devices d SET token_hash = ds.token_hash
FROM device_sessions ds WHERE ds.device_id = d.id;
ALTER TABLE devices ALTER COLUMN token_hash SET NOT NULL;
ALTER TABLE devices ALTER COLUMN user_id SET NOT NULL;
CREATE UNIQUE INDEX idx_devices_user_id_android_id ON devices(user_id, android_id) WHERE android_id IS NOT NULL;

DROP TABLE device_sessions;
