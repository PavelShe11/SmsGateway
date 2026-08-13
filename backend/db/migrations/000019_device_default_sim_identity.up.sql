-- devices.to_sim хранил позицию (физический slot), а не идентичность SIM: -2 "авто",
-- -1 "случайная" (мёртвое значение — ничего в системе никогда не выставляло и не
-- отличало его от -2), 0+ конкретный slot. Slot нестабилен: физическая перестановка
-- лотка меняет, какая SIM сейчас в слоте N, и настройка молча начинает указывать на
-- другую карту. Ровно эта же проблема уже была решена для sims (identity = phone_number,
-- see 000014_sims_persistent_identity) — применяем то же решение к дефолтной SIM
-- устройства: теперь это ссылка на конкретную строку sims, а не число.
ALTER TABLE devices ADD COLUMN default_sim_id UUID REFERENCES sims(id) ON DELETE SET NULL;

-- Лучшее, что можно сделать с историческими данными: взять SIM, которая сейчас физически
-- занимает тот slot, что был записан в to_sim — это единственная трактовка, которая не
-- требует машины времени.
UPDATE devices d
SET default_sim_id = (SELECT s.id FROM sims s WHERE s.device_id = d.id AND s.slot = d.to_sim)
WHERE d.to_sim >= 0;

ALTER TABLE devices DROP COLUMN to_sim;
