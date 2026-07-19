-- SIM становится самостоятельной сущностью: identity = (user_id, phone_number),
-- а не (device_id, slot). device_id/slot — nullable "текущая позиция" SIM,
-- которая может отвязаться (SIM вынута) или переехать на другое устройство/аккаунт.

ALTER TABLE sims ADD COLUMN user_id UUID REFERENCES users(id) ON DELETE CASCADE;
UPDATE sims s SET user_id = d.user_id FROM devices d WHERE d.id = s.device_id;
ALTER TABLE sims ALTER COLUMN user_id SET NOT NULL;

ALTER TABLE sims DROP CONSTRAINT sims_device_id_slot_key;
ALTER TABLE sims ALTER COLUMN device_id DROP NOT NULL;
ALTER TABLE sims ALTER COLUMN slot DROP NOT NULL;

ALTER TABLE sims DROP CONSTRAINT sims_device_id_fkey;
ALTER TABLE sims ADD CONSTRAINT sims_device_id_fkey FOREIGN KEY (device_id) REFERENCES devices(id) ON DELETE SET NULL;

DROP INDEX idx_sims_phone_number;

-- Identity: в рамках одного аккаунта номер телефона однозначно определяет SIM.
CREATE UNIQUE INDEX idx_sims_user_id_phone_number ON sims(user_id, phone_number) WHERE phone_number IS NOT NULL;
-- Fallback-identity для SIM без известного номера: определяется текущей позицией.
CREATE UNIQUE INDEX idx_sims_device_id_slot ON sims(device_id, slot) WHERE phone_number IS NULL;

CREATE INDEX idx_sims_user_id ON sims(user_id);
