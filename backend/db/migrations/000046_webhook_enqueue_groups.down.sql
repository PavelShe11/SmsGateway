-- 000046_webhook_enqueue_groups.down.sql
DROP FUNCTION enqueue_webhook_event(uuid, text, uuid, text, jsonb);
