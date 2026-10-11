-- is_online производен от online_conn_id: до 000024 колонки соединения не было, и старые
-- строки остались с is_online = true без сокета — ни SetOffline (по conn_id), ни pg_cron
-- (по instance_id) их не видят. Чиним данные и фиксируем инвариант на уровне схемы.
UPDATE devices SET is_online = (online_conn_id IS NOT NULL) WHERE is_online <> (online_conn_id IS NOT NULL);

ALTER TABLE devices ADD CONSTRAINT devices_online_consistent
    CHECK (is_online = (online_conn_id IS NOT NULL));
