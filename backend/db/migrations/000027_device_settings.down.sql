-- Откат необратимо схлопывает per-user настройки в одну строку на устройство: у железа,
-- побывавшего у двух аккаунтов, выживет только запись текущего владельца. Это цена
-- возврата к прежней модели, а не дефект отката — вместить две строки в одну колонку
-- нечем.
ALTER TABLE devices
    ADD COLUMN name            VARCHAR(255) NOT NULL DEFAULT '',
    ADD COLUMN is_active       BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN default_sim_id  UUID REFERENCES sims(id) ON DELETE SET NULL,
    ADD COLUMN queue_capacity  INTEGER NOT NULL DEFAULT 30,
    ADD COLUMN balancer_weight INTEGER NOT NULL DEFAULT 1;

UPDATE devices d
SET name            = ds.name,
    is_active       = ds.is_active,
    default_sim_id  = ds.default_sim_id,
    queue_capacity  = ds.queue_capacity,
    balancer_weight = ds.balancer_weight
FROM device_settings ds
WHERE ds.device_id = d.id AND ds.user_id = d.user_id;

ALTER TABLE devices ALTER COLUMN name DROP DEFAULT;
ALTER TABLE devices ADD CONSTRAINT devices_queue_capacity_range
    CHECK (queue_capacity BETWEEN 1 AND 200);
ALTER TABLE devices ADD CONSTRAINT devices_balancer_weight_range
    CHECK (balancer_weight BETWEEN 1 AND 100);

DROP TABLE user_device_defaults;
DROP TABLE device_settings;
