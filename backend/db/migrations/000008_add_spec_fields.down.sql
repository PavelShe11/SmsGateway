ALTER TABLE sms DROP COLUMN IF EXISTS error_message;

ALTER TABLE devices DROP CONSTRAINT IF EXISTS devices_short_id_unique;
ALTER TABLE devices DROP COLUMN IF EXISTS short_id;

ALTER TABLE api_keys DROP COLUMN IF EXISTS last_used_at;
