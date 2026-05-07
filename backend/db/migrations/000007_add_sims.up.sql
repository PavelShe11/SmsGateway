CREATE TABLE sims (
    id        UUID    PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id UUID    NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    slot      INTEGER NOT NULL,
    operator  TEXT    NOT NULL DEFAULT '',
    UNIQUE(device_id, slot)
);

CREATE INDEX idx_sims_device_id ON sims(device_id);

ALTER TABLE sms DROP COLUMN to_sim;
ALTER TABLE sms ADD COLUMN sim_id      UUID REFERENCES sims(id) ON DELETE SET NULL;
ALTER TABLE sms ADD COLUMN sim_took_id UUID REFERENCES sims(id) ON DELETE SET NULL;
