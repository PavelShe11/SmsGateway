-- Смена стратегии отвязки меняет сводку устройств: плитка Held на дашборде видна при hold.
-- Событие device заставит дашборд и статус-бар перечитать сводку, в том числе в других вкладках.
CREATE FUNCTION notify_unbind_strategy_event() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM emit_user_event('device', NEW.id);
    RETURN NULL;
END;
$$;

CREATE TRIGGER users_unbind_strategy_event
    AFTER UPDATE OF unbind_pending_sms_strategy ON users
    FOR EACH ROW
    WHEN (OLD.unbind_pending_sms_strategy IS DISTINCT FROM NEW.unbind_pending_sms_strategy)
    EXECUTE FUNCTION notify_unbind_strategy_event();
