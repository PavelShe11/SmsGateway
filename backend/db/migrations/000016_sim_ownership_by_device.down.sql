DROP INDEX idx_sims_phone_number;

ALTER TABLE sims ADD COLUMN subscription_id BIGINT;
ALTER TABLE sims ADD COLUMN user_id UUID;
UPDATE sims s SET user_id = d.user_id FROM devices d WHERE d.id = s.device_id;
-- SIM без текущего device_id уже "ничья" — восстановить владельца неоткуда, строка
-- теряется при откате. Тот же принятый компромисс, что и в down-миграциях 000014/000015.
DELETE FROM sims WHERE user_id IS NULL;
ALTER TABLE sims ALTER COLUMN user_id SET NOT NULL;
ALTER TABLE sims ADD CONSTRAINT sims_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

CREATE UNIQUE INDEX idx_sims_user_id_phone_number ON sims(user_id, phone_number) WHERE phone_number IS NOT NULL;
CREATE INDEX idx_sims_user_id ON sims(user_id);
