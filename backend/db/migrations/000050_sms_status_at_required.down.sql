ALTER TABLE sms DROP CONSTRAINT sms_status_at_required;
DROP TRIGGER ensure_sms_status_at ON sms;
DROP FUNCTION ensure_sms_status_at();
