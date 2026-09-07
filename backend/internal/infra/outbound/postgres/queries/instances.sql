-- instances.sql
-- name: Heartbeat :exec
-- Один UPSERT — идентично для первой отметки и для всех последующих: инстансу не
-- нужно знать, существует ли уже его строка.
INSERT INTO instances (id, last_seen_at) VALUES ($1, NOW())
ON CONFLICT (id) DO UPDATE SET last_seen_at = NOW();

-- name: RemoveInstance :exec
-- Идемпотентно: вызывается при graceful shutdown независимо от того, успел ли
-- инстанс хоть раз отбить heartbeat.
DELETE FROM instances WHERE id = $1;
