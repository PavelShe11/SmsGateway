-- Владение SIM больше не хранится отдельным полем — определяется транзитивно через
-- sims.device_id -> devices.user_id (см. docs/plans/2026-07-28-sim-ownership-lifecycle.md).
-- Идентичность SIM с известным номером становится глобальной: один физический номер —
-- одна строка, независимо от того, за каким аккаунтом она сейчас числится через device_id.

DROP INDEX idx_sims_user_id_phone_number;
DROP INDEX idx_sims_user_id;

ALTER TABLE sims DROP CONSTRAINT sims_user_id_fkey;
ALTER TABLE sims DROP COLUMN user_id;

-- subscription_id — Android ID слот-биндинга, назначается ОС заново при каждой
-- переустановке SIM/перезагрузке и не переживает переезд SIM на другое устройство —
-- не может служить сигналом идентичности для того, что делает этот план, и нигде не
-- участвует в реальной отправке (мобильное приложение резолвит его заново на месте).
-- carrier_id сохраняем — стабильный ID оператора, не привязан к устройству.
ALTER TABLE sims DROP COLUMN subscription_id;

CREATE UNIQUE INDEX idx_sims_phone_number ON sims(phone_number) WHERE phone_number IS NOT NULL;
