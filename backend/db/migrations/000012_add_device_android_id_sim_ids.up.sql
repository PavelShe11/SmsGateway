ALTER TABLE devices ADD COLUMN android_id TEXT;

CREATE UNIQUE INDEX idx_devices_user_id_android_id ON devices(user_id, android_id) WHERE android_id IS NOT NULL;

ALTER TABLE sims ADD COLUMN subscription_id BIGINT;
ALTER TABLE sims ADD COLUMN carrier_id INTEGER;
ALTER TABLE sims ADD COLUMN phone_number TEXT;
