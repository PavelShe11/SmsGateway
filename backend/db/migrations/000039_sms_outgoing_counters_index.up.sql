-- Счётчик исходящих дашборда (CountOutgoingForPeriod): покрывающий частичный индекс, чтобы
-- считать по узкому индексу (Index Only Scan), а не читать широкие строки всех исходящих SMS
-- аккаунта. Колонки в INCLUDE — те, что читает запрос; в поиске они не участвуют.
-- Меняя запрос, держать INCLUDE в соответствии с его колонками.
CREATE INDEX idx_sms_outgoing_counters ON sms (user_id)
  INCLUDE (status, created_at, processing_at, sent_at, updated_at)
  WHERE direction = 'outgoing';
