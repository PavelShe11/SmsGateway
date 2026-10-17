-- Подзапрос backlog в FindAllDevicesByUserID / FindDeviceByID считает неназначенные pending-SMS
-- устройства; без индекса это полный проход по sms на каждое устройство.
CREATE INDEX IF NOT EXISTS idx_sms_backlog ON sms (requested_device_id)
    WHERE assigned_device_id IS NULL AND status = 'pending';
