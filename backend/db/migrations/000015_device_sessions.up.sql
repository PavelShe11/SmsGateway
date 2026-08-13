CREATE TABLE device_sessions (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id  UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash VARCHAR(64) NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    UNIQUE (device_id, user_id)
);

CREATE UNIQUE INDEX idx_device_sessions_token_hash ON device_sessions(token_hash);

-- backfill: одна сессия на каждую существующую строку devices
INSERT INTO device_sessions (device_id, user_id, token_hash)
SELECT id, user_id, token_hash FROM devices;

ALTER TABLE devices ALTER COLUMN user_id DROP NOT NULL;
ALTER TABLE devices DROP COLUMN token_hash;

DROP INDEX idx_devices_user_id_android_id;
CREATE UNIQUE INDEX idx_devices_android_id ON devices(android_id)
    WHERE android_id IS NOT NULL AND android_id != '9774d56d682e549c';

ALTER TABLE users ADD COLUMN unbind_pending_sms_strategy TEXT NOT NULL DEFAULT 'reassign';
