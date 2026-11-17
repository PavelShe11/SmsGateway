ALTER TABLE sms DISABLE TRIGGER sms_user_event;
INSERT INTO sms_statuses (name) VALUES ('processing');
UPDATE sms SET status = 'processing' WHERE status = 'on_device';
DELETE FROM sms_statuses WHERE name = 'on_device';
ALTER TABLE sms RENAME COLUMN on_device_at TO processing_at;
ALTER INDEX idx_sms_out_user_on_device RENAME TO idx_sms_out_user_processing;
ALTER TABLE sms ENABLE TRIGGER sms_user_event;
