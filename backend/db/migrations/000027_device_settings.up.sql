-- Настройки принадлежат ПАРЕ (устройство, пользователь), а не устройству. Строка devices
-- одна на физическое железо (уникальный android_id) и переживает отвязку, лишь меняя
-- владельца через SetOwner — поэтому колонка на devices по построению общая для всех
-- аккаунтов, которые когда-либо владели телефоном, и настройки утекали следующему.
--
-- PRIMARY KEY (device_id, user_id) — и требуемая уникальность сочетания, и индекс под
-- джойн по владельцу, которым теперь читается каждая настройка. Отдельный суррогатный id
-- не заводится: обращений «по id настройки» в системе нет, адресуется всегда пара.
--
-- ON DELETE CASCADE с обеих сторон: физически удалённое устройство и удалённый аккаунт
-- не оставляют настроек, которые некому и не для чего восстанавливать.
CREATE TABLE device_settings (
    device_id       UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name            VARCHAR(255) NOT NULL,
    is_active       BOOLEAN NOT NULL DEFAULT true,
    -- ON DELETE SET NULL — та же семантика, что была у devices.default_sim_id
    -- (000019_device_default_sim_identity): выбранная SIM исчезла — настройка тихо
    -- откатывается в "авто", а не роняет строку настроек целиком.
    default_sim_id  UUID REFERENCES sims(id) ON DELETE SET NULL,
    queue_capacity  INTEGER NOT NULL DEFAULT 30,
    balancer_weight INTEGER NOT NULL DEFAULT 1,
    created_at      TIMESTAMP NOT NULL DEFAULT NOW(),
    PRIMARY KEY (device_id, user_id),
    CONSTRAINT device_settings_queue_capacity_range CHECK (queue_capacity BETWEEN 1 AND 200),
    CONSTRAINT device_settings_balancer_weight_range CHECK (balancer_weight BETWEEN 1 AND 100)
);

-- Слепок «с чем заводится каждое новое устройство». Строка необязательна: её отсутствие
-- означает «дефолты СУБД», и провижининг это учитывает (см. ProvisionDeviceSettings).
-- Поэтому бэкфилла на существующих пользователей здесь нет — им нечего переносить.
--
-- name в слепок не входит: имя приезжает из bind-запроса телефона (модель железа), общего
-- значения «по умолчанию» у него быть не может. default_sim_id тоже: он ссылается на
-- конкретную строку sims, а SIM у каждого устройства своя.
CREATE TABLE user_device_defaults (
    user_id         UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    is_active       BOOLEAN NOT NULL DEFAULT true,
    queue_capacity  INTEGER NOT NULL DEFAULT 30,
    balancer_weight INTEGER NOT NULL DEFAULT 1,
    CONSTRAINT user_device_defaults_queue_capacity_range CHECK (queue_capacity BETWEEN 1 AND 200),
    CONSTRAINT user_device_defaults_balancer_weight_range CHECK (balancer_weight BETWEEN 1 AND 100)
);

-- Бэкфилл: текущие настройки каждого устройства достаются его нынешнему владельцу.
-- Отвязанные (user_id IS NULL) пропускаются — пары, которой принадлежала бы настройка,
-- уже не существует, а угадывать прежнего владельца не по чему.
INSERT INTO device_settings (device_id, user_id, name, is_active, default_sim_id, queue_capacity, balancer_weight)
SELECT id, user_id, name, is_active, default_sim_id, queue_capacity, balancer_weight
FROM devices
WHERE user_id IS NOT NULL;

-- CHECK-ограничения devices_queue_capacity_range и devices_balancer_weight_range
-- уходят вместе со своими колонками, отдельного DROP CONSTRAINT не требуется.
ALTER TABLE devices
    DROP COLUMN name,
    DROP COLUMN is_active,
    DROP COLUMN default_sim_id,
    DROP COLUMN queue_capacity,
    DROP COLUMN balancer_weight;
