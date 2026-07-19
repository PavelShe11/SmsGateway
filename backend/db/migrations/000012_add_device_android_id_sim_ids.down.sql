ALTER TABLE sims DROP COLUMN phone_number;
ALTER TABLE sims DROP COLUMN carrier_id;
ALTER TABLE sims DROP COLUMN subscription_id;

DROP INDEX idx_devices_user_id_android_id;
ALTER TABLE devices DROP COLUMN android_id;
