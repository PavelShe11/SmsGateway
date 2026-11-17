DROP TRIGGER reset_device_readiness ON devices;
DROP FUNCTION reset_device_readiness();
DROP INDEX idx_sms_pending_delivery;
ALTER TABLE sms DROP COLUMN delivery_conn_id;
ALTER TABLE devices DROP CONSTRAINT devices_ready_requires_online;
ALTER TABLE devices DROP COLUMN status;
