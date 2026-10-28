-- Счётчики дашборда по исходящим SMS. Без CONCURRENTLY: golang-migrate исполняет файл одним
-- мультистейтмент-запросом в неявной транзакции, а CREATE INDEX CONCURRENTLY в ней недопустим.

-- текущие статусы: pending/processing читаются по узкому диапазону,
-- sent считается index-only scan по индексу вместо таблицы
CREATE INDEX idx_sms_out_user_status
  ON sms (user_id, status) WHERE direction = 'outgoing';

-- 24-часовые счётчики: каждый берёт только строки за сутки
CREATE INDEX idx_sms_out_user_created
  ON sms (user_id, created_at) WHERE direction = 'outgoing';

CREATE INDEX idx_sms_out_user_processing
  ON sms (user_id, processing_at) WHERE direction = 'outgoing' AND processing_at IS NOT NULL;

CREATE INDEX idx_sms_out_user_sent
  ON sms (user_id, sent_at) WHERE direction = 'outgoing' AND sent_at IS NOT NULL;

-- status в INCLUDE, чтобы фильтровать по статусу без обращения к таблице
CREATE INDEX idx_sms_out_user_updated
  ON sms (user_id, updated_at) INCLUDE (status) WHERE direction = 'outgoing';
