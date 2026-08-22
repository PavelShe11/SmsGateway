-- name: CreateSms :one
INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, device_id, sim_id)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, user_id, message, correspondent_phone_number, direction, status, error_message, device_id, assigned_device_id, device_took_id, sim_id, sim_took_id, created_at, updated_at;

-- name: CreateIncomingSms :one
INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, device_took_id, sim_took_id)
VALUES ($1, $2, $3, 'incoming', 'pending', $4, $5)
RETURNING id, user_id, message, correspondent_phone_number, direction, status, error_message, device_id, assigned_device_id, device_took_id, sim_id, sim_took_id, created_at, updated_at;

-- name: FindSmsByID :one
SELECT
    s.id, s.user_id, s.message, s.correspondent_phone_number, s.direction, s.status, s.error_message,
    s.device_id, s.assigned_device_id, s.device_took_id, s.sim_id, s.sim_took_id, s.created_at, s.updated_at,
    d_took.name AS device_took_name,
    s_took.slot AS sim_took_slot
FROM sms s
LEFT JOIN devices d_took ON d_took.id = s.device_took_id
LEFT JOIN sims s_took ON s_took.id = s.sim_took_id
WHERE s.id = $1 AND s.user_id = $2
LIMIT 1;

-- name: UpdateSmsStatus :exec
UPDATE sms
SET status = $1, error_message = $2, updated_at = NOW()
WHERE id = $3 AND user_id = $4;

-- name: UpdateSmsDeviceTook :exec
-- Первый отчёт устройства (обычно processing) фиксирует SMS за ним — device_took_id ещё
-- NULL, поэтому фиксация разрешается только если SMS этому устройству и была ВЫДАНА
-- (assigned_device_id), иначе чужое устройство могло бы присвоить себе невыданную задачу.
-- Именно assigned_device_id, а не device_id: у ничьей SMS device_id остаётся NULL (это
-- пожелание пользователя, а не выдача), и первый processing по ней был бы отвергнут.
-- Последующие отчёты (sent/delivered/...) проходят уже по проставленному device_took_id и
-- от текущей выдачи не зависят — взявшее задачу устройство обязано довести её до конца
-- даже после того, как перестало принадлежать этому аккаунту (§19).
UPDATE sms SET device_took_id = $1, sim_took_id = $2, status = $3, error_message = $4, updated_at = NOW()
WHERE id = $5
  AND (device_took_id = $1 OR (device_took_id IS NULL AND assigned_device_id = $1));

-- name: DeleteSms :exec
DELETE FROM sms WHERE id = $1 AND user_id = $2;

-- name: DeviceHasAnySms :one
-- Проверяется ПОСЛЕ применения unbind-стратегии (см. service.UnbindDevice): для "reassign"
-- стратегия уже обнулила device_id и assigned_device_id у pending SMS, поэтому останется
-- только device_took_id (реальная история отправки). Для "cancel"/"hold" они намеренно не
-- зануляются — их нужно учитывать здесь, иначе устройство будет ошибочно удалено физически,
-- а ON DELETE SET NULL на sms.device_id/assigned_device_id молча превратит cancel/hold
-- обратно в reassign.
SELECT EXISTS(
    SELECT 1 FROM sms
    WHERE device_took_id = $1 OR device_id = $1 OR assigned_device_id = $1
) AS has_any;

-- name: ClearDeviceIDForPendingSms :exec
-- "reassign": SMS должна снова стать ничьей — снимается и пожелание пользователя (device_id),
-- и выдача сервера (assigned_device_id).
UPDATE sms SET device_id = NULL, assigned_device_id = NULL, updated_at = NOW()
WHERE (device_id = $1 OR assigned_device_id = $1) AND user_id = $2 AND status = 'pending';

-- name: CancelPendingSmsForDevice :exec
UPDATE sms SET status = 'canceled', updated_at = NOW()
WHERE (device_id = $1 OR assigned_device_id = $1) AND user_id = $2 AND status = 'pending';

-- name: SimHasAnySms :one
-- Зеркально DeviceHasAnySms: проверяется ПОСЛЕ применения стратегии. sim_took_id — SIM
-- реально использовалась при отправке (история, стратегия её не трогает); sim_id — ещё
-- не отправленная SMS, явно адресованная этой SIM ("cancel"/"hold" намеренно его не
-- зануляют, поэтому такие SMS тоже должны здесь учитываться).
SELECT EXISTS(
    SELECT 1 FROM sms WHERE sim_took_id = $1 OR sim_id = $1
) AS has_any;

-- name: ClearSimIDForPendingSms :exec
UPDATE sms SET sim_id = NULL, updated_at = NOW()
WHERE sim_id = $1 AND user_id = $2 AND status = 'pending';

-- name: CancelPendingSmsForSim :exec
UPDATE sms SET status = 'canceled', updated_at = NOW()
WHERE sim_id = $1 AND user_id = $2 AND status = 'pending';

-- name: ListSms :many
SELECT
    s.id, s.user_id, s.message, s.correspondent_phone_number, s.direction, s.status, s.error_message,
    s.device_id, s.assigned_device_id, s.device_took_id, s.sim_id, s.sim_took_id, s.created_at, s.updated_at,
    d_took.name AS device_took_name,
    s_took.slot AS sim_took_slot
FROM sms s
LEFT JOIN devices d_took ON d_took.id = s.device_took_id
LEFT JOIN sims s_took ON s_took.id = s.sim_took_id
WHERE s.user_id = @user_id
  AND (@search::text = '' OR s.message ILIKE '%' || @search || '%' OR s.correspondent_phone_number ILIKE '%' || @search || '%')
  AND (@filter_status::text = '' OR s.status = ANY(string_to_array(@filter_status, ',')))
  AND (@filter_direction::text = '' OR s.direction::text = @filter_direction)
  AND (@filter_correspondent_phone::text = '' OR s.correspondent_phone_number ILIKE '%' || @filter_correspondent_phone || '%')
  AND (@filter_device::text = '' OR s.device_id::text = @filter_device
       OR s.assigned_device_id::text = @filter_device
       OR s.device_took_id::text = @filter_device)
  AND (@date_from::timestamp = '0001-01-01' OR s.created_at >= @date_from)
  AND (@date_to::timestamp = '0001-01-01' OR s.created_at <= @date_to)
ORDER BY
    CASE WHEN @sort_desc::bool THEN NULL END,
    CASE WHEN @sort_desc::bool THEN s.created_at END DESC,
    s.created_at ASC
LIMIT @page_size OFFSET @page_offset;

-- name: CountSms :one
SELECT COUNT(*)
FROM sms s
WHERE s.user_id = @user_id
  AND (@search::text = '' OR s.message ILIKE '%' || @search || '%' OR s.correspondent_phone_number ILIKE '%' || @search || '%')
  AND (@filter_status::text = '' OR s.status = ANY(string_to_array(@filter_status, ',')))
  AND (@filter_direction::text = '' OR s.direction::text = @filter_direction)
  AND (@filter_correspondent_phone::text = '' OR s.correspondent_phone_number ILIKE '%' || @filter_correspondent_phone || '%')
  AND (@filter_device::text = '' OR s.device_id::text = @filter_device
       OR s.assigned_device_id::text = @filter_device
       OR s.device_took_id::text = @filter_device)
  AND (@date_from::timestamp = '0001-01-01' OR s.created_at >= @date_from)
  AND (@date_to::timestamp = '0001-01-01' OR s.created_at <= @date_to);

-- name: CountSmsByStatus :many
SELECT s.status, COUNT(*) AS count
FROM sms s
WHERE s.user_id = $1
GROUP BY s.status;

-- name: FindPendingSmsForDevice :one
SELECT
    s.id, s.user_id, s.message, s.correspondent_phone_number, s.direction, s.status, s.error_message,
    s.device_id, s.assigned_device_id, s.device_took_id, s.sim_id, s.sim_took_id, s.created_at, s.updated_at,
    sim.slot AS sim_slot
FROM sms s
LEFT JOIN sims sim ON sim.id = s.sim_id
WHERE s.user_id = $1
  AND s.direction = 'outgoing'
  AND s.status = 'pending'
  AND EXISTS (SELECT 1 FROM devices d WHERE d.id = $2 AND d.is_active = true)
  -- Адресация: чего хотел пользователь (device_id/sim_id — "requested" из §0).
  AND (
    (s.device_id IS NULL AND s.sim_id IS NULL)
    OR s.device_id = $2
    OR (s.sim_id IS NOT NULL AND sim.device_id = $2)
    OR (
      -- "hold": SMS всё ещё прибита к другому устройству, но то устройство сейчас
      -- не принадлежит владельцу этой SMS (отвязано или переехало к другому аккаунту) —
      -- отдаём любому онлайн-устройству этого юзера, как будто она никогда не была адресована.
      s.device_id IS NOT NULL AND s.device_id != $2
      AND NOT EXISTS (SELECT 1 FROM devices pd WHERE pd.id = s.device_id AND pd.user_id = s.user_id)
    )
  )
  -- Назначение и гейт (§2). Разделены намеренно: SMS, уже выданная этому телефону, место
  -- занимает и проходит без проверки — иначе телефон с полной очередью после реконнекта
  -- не получил бы заново ни одной своей задачи и не смог бы её освободить. Свободное
  -- место нужно только под НОВОЕ назначение.
  AND (
    s.assigned_device_id = $2
    OR (
      (
        s.assigned_device_id IS NULL
        -- Зеркалит "hold"-исключение выше: выдана устройству, которое больше не наше.
        OR NOT EXISTS (SELECT 1 FROM devices ad
                       WHERE ad.id = s.assigned_device_id AND ad.user_id = s.user_id)
      )
      AND (SELECT d.queue_capacity FROM devices d WHERE d.id = $2) >
          (SELECT COUNT(*) FROM sms o
           WHERE o.assigned_device_id = $2 AND o.status IN ('pending', 'processing'))
    )
  )
-- id ASC вторичным ключом: при совпадении created_at до микросекунды порядок между
-- такими строками иначе не определён (§3).
ORDER BY s.created_at ASC, s.id ASC
LIMIT 1;

-- name: ClaimSmsForDevice :execrows
-- Клейм — это ВЫДАЧА устройству (s.assigned_device_id), а не смена статуса: статус остаётся
-- 'pending', пока само устройство не подтвердит приём задачи через PATCH /sms/{id}
-- {status: processing} (см. UpdateSmsDeviceTook). Атомарно перепроверяет владение прямо
-- в CAS: между выбором кандидата (FindPendingSmsForDevice) и этим захватом устройство или
-- выбранная SIM могли уже уйти к другому аккаунту через параллельный heartbeat/отвязку —
-- если так, 0 affected rows. Гейт здесь повторяется намеренно: между SELECT и UPDATE место
-- мог занять параллельный проход.
UPDATE sms s
SET assigned_device_id = $1, updated_at = NOW()
FROM devices d
WHERE s.id = $2
  AND s.status = 'pending'
  AND d.id = $1
  AND d.user_id = s.user_id
  AND (s.sim_id IS NULL OR EXISTS (
    SELECT 1 FROM sims sim WHERE sim.id = s.sim_id AND sim.device_id = $1
  ))
  AND (
    -- ещё никому не выдана: обычный захват, здесь и разрешается гонка между устройствами
    s.assigned_device_id IS NULL
    -- уже наша: повторная выдача той же задачи, ACK по которой ещё не пришёл
    OR s.assigned_device_id = $1
    -- выдана устройству, которое больше не принадлежит владельцу SMS — перезаписываем
    OR NOT EXISTS (SELECT 1 FROM devices ad
                   WHERE ad.id = s.assigned_device_id AND ad.user_id = s.user_id)
  )
  AND (
    -- переотправка уже выданного места не требует, новое назначение — требует
    s.assigned_device_id = $1
    OR d.queue_capacity > (SELECT COUNT(*) FROM sms o
                           WHERE o.assigned_device_id = $1 AND o.status IN ('pending', 'processing'))
  );

-- name: CountSmsByStatusForPeriod :many
SELECT status, COUNT(*) AS count
FROM sms
WHERE user_id = $1
  AND direction = 'outgoing'
  AND ($2::timestamptz = '0001-01-01'::timestamptz OR created_at >= $2)
GROUP BY status;

-- name: CountIncomingForPeriod :one
SELECT COUNT(*) FROM sms
WHERE user_id = $1
  AND direction = 'incoming'
  AND ($2::timestamptz = '0001-01-01'::timestamptz OR created_at >= $2);

-- name: CreateIncomingSmsBatch :exec
INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, device_took_id, sim_took_id)
SELECT sqlc.arg(user_id)::uuid,
       unnest(sqlc.arg(messages)::text[]),
       unnest(sqlc.arg(phone_numbers)::text[]),
       'incoming',
       'pending',
       sqlc.arg(device_took_id)::uuid,
       NULLIF(unnest(sqlc.arg(sim_took_ids)::text[]), '')::uuid;
