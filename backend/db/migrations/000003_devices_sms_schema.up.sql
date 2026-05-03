-- devices
CREATE TABLE devices (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash     VARCHAR(64) NOT NULL,
    name           VARCHAR(255) NOT NULL,
    is_active      BOOLEAN NOT NULL DEFAULT true,
    to_sim         INTEGER NOT NULL DEFAULT -2,
    sms_delay      INTEGER NOT NULL DEFAULT 0,
    battery        INTEGER NOT NULL DEFAULT 0,
    is_charging    BOOLEAN NOT NULL DEFAULT false,
    is_online      BOOLEAN NOT NULL DEFAULT false,
    last_online_at TIMESTAMP,
    sim_list       JSONB NOT NULL DEFAULT '[]',
    created_at     TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_devices_token_hash ON devices(token_hash);
CREATE INDEX idx_devices_user_id ON devices(user_id);

-- sms direction enum
CREATE TYPE sms_direction AS ENUM ('outgoing', 'incoming');

-- sms status enum
CREATE TYPE sms_status AS ENUM (
    'pending', 'processing', 'sent', 'send_error', 'delivered', 'delivery_error'
);

-- sms
CREATE TABLE sms (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id        UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    message        TEXT NOT NULL,
    phone_number   VARCHAR(20) NOT NULL,
    direction      sms_direction NOT NULL,
    status         sms_status NOT NULL DEFAULT 'pending',
    device_id      UUID REFERENCES devices(id) ON DELETE SET NULL,
    device_took_id UUID REFERENCES devices(id) ON DELETE SET NULL,
    to_sim         INTEGER,
    created_at     TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_sms_user_id_created_at ON sms(user_id, created_at DESC);
CREATE INDEX idx_sms_status_device_id ON sms(status, device_id);
