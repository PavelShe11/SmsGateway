CREATE TABLE device_binding_codes (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    code       VARCHAR(16) NOT NULL UNIQUE,
    expires_at TIMESTAMP NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_device_binding_codes_code ON device_binding_codes(code);
CREATE INDEX idx_device_binding_codes_user_id ON device_binding_codes(user_id);
