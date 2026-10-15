-- Контекст трейса триггера (W3C traceparent): проход воркера ссылается на трейс запроса,
-- который его вызвал. NULL — трейса не было или трассировка выключена.
ALTER TABLE dispatch_tasks ADD COLUMN traceparent TEXT;
