DROP INDEX IF EXISTS idx_sms_assigned_device_id_status;
ALTER TABLE sms DROP COLUMN assigned_device_id;
ALTER TABLE devices DROP CONSTRAINT devices_queue_capacity_range;
ALTER TABLE devices DROP COLUMN queue_capacity;
