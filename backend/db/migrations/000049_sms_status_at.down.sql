DROP INDEX IF EXISTS idx_sms_user_status_at;
ALTER TABLE sms DROP COLUMN status_at;
