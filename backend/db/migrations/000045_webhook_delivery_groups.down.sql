-- 000045_webhook_delivery_groups.down.sql
DROP FUNCTION normalize_webhook_group(uuid, text, uuid);
DROP INDEX webhook_deliveries_group_order;
DROP INDEX webhook_deliveries_waiting_unique;
DROP FUNCTION webhook_group_key(uuid, text, uuid);
DROP FUNCTION webhook_event_priority(text);
UPDATE webhooks SET events = array_remove(
    array_replace(events, 'device:deleted', 'device:delete'), 'device:info_updated');
DELETE FROM webhook_deliveries WHERE event = 'device:info_updated';
UPDATE webhook_deliveries SET event = 'device:delete' WHERE event = 'device:deleted';
ALTER TABLE webhook_deliveries DROP CONSTRAINT webhook_entity_type_check;
ALTER TABLE webhook_deliveries DROP COLUMN lease_token;
ALTER TABLE webhook_deliveries DROP COLUMN entity_id;
ALTER TABLE webhook_deliveries DROP COLUMN entity_type;
ALTER TABLE webhook_deliveries RENAME COLUMN create_at TO occurred_at;
ALTER TABLE webhook_deliveries ALTER COLUMN occurred_at SET DEFAULT NOW();
-- Отброшенные события и удалённые приватные поля откатом не восстанавливаются.
