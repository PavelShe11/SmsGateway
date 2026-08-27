DROP INDEX IF EXISTS idx_sms_pending_queue;
ALTER TABLE sms DROP COLUMN IF EXISTS handed_at;
ALTER TABLE sms DROP COLUMN IF EXISTS assigned_at;
ALTER TABLE sms RENAME COLUMN requested_sim_id TO sim_id;
ALTER TABLE sms RENAME COLUMN requested_device_id TO device_id;
