-- §0 docs/sms-dispatch-design.md: device_id нёс три смысла сразу. Оставляем ему один —
-- пожелание пользователя, которое сервер никогда не переписывает.
ALTER TABLE sms RENAME COLUMN device_id TO requested_device_id;
ALTER TABLE sms RENAME COLUMN sim_id TO requested_sim_id;

-- Когда зафиксирована выдача. Логика на этом поле не держится (она держится на
-- assigned_device_id) — оно для диагностики залипших SMS.
ALTER TABLE sms ADD COLUMN assigned_at TIMESTAMPTZ;

-- Когда сервер начал отдавать задачу в сокет. NULL — телефон об SMS точно не знает,
-- бронь можно пересмотреть и отдать другому; не NULL — вероятно знает, и SMS ждёт
-- только его (§16). Это единственная граница между «отобрать безопасно» и «нельзя».
ALTER TABLE sms ADD COLUMN handed_at TIMESTAMPTZ;

-- Бэкфилл в консервативную сторону: у выданных до этой миграции обеих отметок нет,
-- но выдача состоялась и задача, скорее всего, уже уехала на телефон. Ошибка в эту
-- сторону даёт задержку, в обратную — дубль (§18).
UPDATE sms SET assigned_at = updated_at, handed_at = updated_at
WHERE assigned_device_id IS NOT NULL AND status IN ('pending', 'processing');

-- Под этап 4 стадии 1 (§7): FIFO-очередь аккаунта одним проходом по индексу.
CREATE INDEX idx_sms_pending_queue ON sms(user_id, created_at, id)
    WHERE direction = 'outgoing' AND status = 'pending';
