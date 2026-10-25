-- Время входа в processing и sent — для счётчиков дашборда «сколько вошло за период». Только
-- у этих двух статусов его не восстановить: из них SMS уходит дальше, и updated_at к тому
-- моменту уже перезаписан. pending — это created_at (SMS рождается в нём и не возвращается),
-- терминальные — updated_at (после входа в терминальный строку ничто не меняет).
ALTER TABLE sms ADD COLUMN processing_at TIMESTAMPTZ;
ALTER TABLE sms ADD COLUMN sent_at TIMESTAMPTZ;

-- Бэкфилл одним проходом: точного времени у старых строк нет, берём последнее изменение
-- по тому же правилу, что в UpdateSmsStatus, — колонка заполнена, если текущий статус
-- лежит в её поддереве.
UPDATE sms SET
    processing_at = CASE WHEN status IN ('processing', 'sent', 'send_error', 'delivered', 'delivery_error')
                         THEN updated_at END,
    sent_at       = CASE WHEN status IN ('sent', 'delivered', 'delivery_error')
                         THEN updated_at END
WHERE status NOT IN ('pending', 'canceled');
