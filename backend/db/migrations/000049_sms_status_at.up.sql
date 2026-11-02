-- Unknown historical/device event times stay NULL: updated_at is synchronization time.
ALTER TABLE sms ADD COLUMN status_at timestamptz;
CREATE INDEX idx_sms_user_status_at ON sms (user_id, status_at DESC NULLS LAST, id);
