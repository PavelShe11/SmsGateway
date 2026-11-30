-- name: CreateBindingSession :one
INSERT INTO device_binding_sessions (user_id, expires_at)
VALUES ($1, $2)
RETURNING *;

-- name: LockUnboundBindingSession :one
-- FOR UPDATE: второе устройство с той же ссылкой ждёт коммита первого, после чего
-- непривязанной сессии уже нет. Вызывать только внутри транзакции.
SELECT * FROM device_binding_sessions
WHERE id = $1 AND bound_device_id IS NULL
FOR UPDATE;

-- name: MarkBindingSessionBound :exec
UPDATE device_binding_sessions SET bound_device_id = $2 WHERE id = $1;

-- name: FindBindingSessionForUser :one
SELECT * FROM device_binding_sessions WHERE id = $1 AND user_id = $2;
