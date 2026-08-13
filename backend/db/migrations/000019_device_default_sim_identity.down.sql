ALTER TABLE devices ADD COLUMN to_sim INTEGER NOT NULL DEFAULT -2;

UPDATE devices d
SET to_sim = COALESCE((SELECT s.slot FROM sims s WHERE s.id = d.default_sim_id), -2)
WHERE d.default_sim_id IS NOT NULL;

ALTER TABLE devices DROP COLUMN default_sim_id;
