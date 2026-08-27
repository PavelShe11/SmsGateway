ALTER TABLE devices DROP CONSTRAINT IF EXISTS devices_balancer_weight_range;
ALTER TABLE devices DROP COLUMN IF EXISTS balancer_weight;
DROP TABLE IF EXISTS balancer_smooth_weight;
DROP TABLE IF EXISTS balancer_native_weight;
DROP TABLE IF EXISTS balancer_round_robin;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_balancer_strategy_valid;
ALTER TABLE users DROP COLUMN IF EXISTS balancer_strategy;
