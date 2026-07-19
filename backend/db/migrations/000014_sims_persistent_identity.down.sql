DROP INDEX idx_sims_user_id;
DROP INDEX idx_sims_device_id_slot;
DROP INDEX idx_sims_user_id_phone_number;

CREATE INDEX idx_sims_phone_number ON sims(phone_number) WHERE phone_number IS NOT NULL;

ALTER TABLE sims DROP CONSTRAINT sims_device_id_fkey;
ALTER TABLE sims ADD CONSTRAINT sims_device_id_fkey FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE CASCADE;

ALTER TABLE sims ALTER COLUMN slot SET NOT NULL;
ALTER TABLE sims ALTER COLUMN device_id SET NOT NULL;
ALTER TABLE sims ADD CONSTRAINT sims_device_id_slot_key UNIQUE (device_id, slot);

ALTER TABLE sims DROP COLUMN user_id;
