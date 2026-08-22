-- Ёмкость очереди устройства (§2 docs/sms-dispatch-design.md): сколько SMS сервер держит
-- выданными этому телефону одновременно. Дефолт 30: любое конкретное число будет неверным
-- для кого-то из существующих пользователей, поэтому взят рабочий порядок величины.
-- Верхняя граница 200, а не 500 из §2: ёмкость N держит до 2N живых PendingIntent на
-- телефоне (sentIntent + deliveredIntent на каждую SMS в работе), а потолок Android по их
-- числу не измерялся — 400 заведомо ниже любого правдоподобного.
-- Ноль запрещён: "включён, но с нулевой квотой" снаружи неотличимо от "выключен", а
-- выключение уже делает is_active (§11).
ALTER TABLE devices ADD COLUMN queue_capacity INTEGER NOT NULL DEFAULT 30;
ALTER TABLE devices ADD CONSTRAINT devices_queue_capacity_range
    CHECK (queue_capacity BETWEEN 1 AND 200);

-- Разделение "пожелание пользователя" / "выдача сервера" (§0). device_id остаётся
-- пожеланием и сервером больше не переписывается; сюда пишет клейм (ClaimSmsForDevice).
-- ON DELETE SET NULL — как у device_id: удалённое устройство не должно держать место.
ALTER TABLE sms ADD COLUMN assigned_device_id UUID REFERENCES devices(id) ON DELETE SET NULL;

-- Под гейт: COUNT(*) WHERE assigned_device_id = D AND status IN ('pending','processing').
CREATE INDEX idx_sms_assigned_device_id_status ON sms(assigned_device_id, status)
    WHERE assigned_device_id IS NOT NULL;

-- Бэкфилл по консервативной стороне (см. "Corner case — бэкфилл" в плане): выданное
-- отличить от адресованного нельзя, и лишний счёт безопаснее потерянной привязки.
UPDATE sms SET assigned_device_id = device_id
WHERE device_id IS NOT NULL AND status IN ('pending', 'processing');
