-- Technical rename: retain lifecycle timestamps and do not publish a delivery event.
-- sms_user_event is the only row trigger producing SMS notifications; webhook events
-- are enqueued by services, not by a database trigger.
ALTER TABLE sms DISABLE TRIGGER sms_user_event;
INSERT INTO sms_statuses (name) VALUES ('on_device');
UPDATE sms SET status = 'on_device' WHERE status = 'processing';
DELETE FROM sms_statuses WHERE name = 'processing';
ALTER TABLE sms RENAME COLUMN processing_at TO on_device_at;
ALTER INDEX idx_sms_out_user_processing RENAME TO idx_sms_out_user_on_device;
ALTER TABLE sms ENABLE TRIGGER sms_user_event;
