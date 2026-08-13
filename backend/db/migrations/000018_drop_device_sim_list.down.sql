ALTER TABLE devices ADD COLUMN sim_list JSONB NOT NULL DEFAULT '[]'::jsonb;
