ALTER TABLE sms ADD COLUMN error_message TEXT;

ALTER TABLE devices ADD COLUMN short_id VARCHAR(8);
UPDATE devices SET short_id = UPPER(LEFT(REPLACE(id::text, '-', ''), 6));
ALTER TABLE devices ALTER COLUMN short_id SET NOT NULL;
ALTER TABLE devices ADD CONSTRAINT devices_short_id_unique UNIQUE (short_id);

ALTER TABLE api_keys ADD COLUMN last_used_at TIMESTAMPTZ;
