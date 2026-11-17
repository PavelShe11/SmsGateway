-- name: CreateSms :one
INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, requested_device_id, requested_sim_id, status_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
RETURNING id, user_id, message, correspondent_phone_number, direction, status, error_message, requested_device_id, assigned_device_id, delivery_conn_id, device_took_id, requested_sim_id, sim_took_id, created_at, updated_at, status_at;

-- name: CreateIncomingSms :one
INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, device_took_id, sim_took_id)
VALUES ($1, $2, $3, 'incoming', 'received', $4, $5)
RETURNING id, user_id, message, correspondent_phone_number, direction, status, error_message, requested_device_id, assigned_device_id, delivery_conn_id, device_took_id, requested_sim_id, sim_took_id, created_at, updated_at, status_at;

-- name: FindSmsByID :one
SELECT
    s.id, s.user_id, s.message, s.correspondent_phone_number, s.direction, s.status, s.error_message,
    s.requested_device_id, s.assigned_device_id, s.delivery_conn_id, s.device_took_id, s.requested_sim_id, s.sim_took_id, s.created_at, s.updated_at, s.status_at,
    ds_took.name AS device_took_name,
    s_took.slot AS sim_took_slot
FROM sms s
-- Джойн по s.user_id, а не по текущему владельцу устройства: имя показывается владельцу
-- SMS, значит берётся его строка настроек. Устройство, уехавшее к другому аккаунту, для
-- этой SMS всё равно называется так, как его звал её владелец.
-- LEFT JOIN: настроек может не быть (device_took_id NULL или устройство уже не этого
-- аккаунта) — имя тогда пустое, а строка SMS остаётся.
LEFT JOIN device_settings ds_took ON ds_took.device_id = s.device_took_id AND ds_took.user_id = s.user_id
LEFT JOIN sims s_took ON s_took.id = s.sim_took_id
WHERE s.id = $1 AND s.user_id = $2
LIMIT 1;

-- name: UpdateSmsStatus :one
-- Возвращает обновлённую строку в той же форме, что FindSmsByID: тело вебхука собирается
-- из результата записи, без повторного чтения. Ноль строк — SMS с таким id у пользователя нет.
-- Колонки в UPDATE квалифицированы: анализатор sqlc затягивает колонки CTE в область
-- видимости основного запроса, и голый id для него неоднозначен.
WITH upd AS (
    UPDATE sms u
    SET status = $1, error_message = $2, updated_at = NOW(),
        status_at = CASE WHEN u.status IS DISTINCT FROM $1::varchar THEN NOW() ELSE u.status_at END,
        -- Время входа в on_device и sent: ставится и при «прыжке» через статус (pending →
        -- delivered заполнит оба), уже стоящее не перезаписывается. Списки — поддеревья
        -- on_device и sent из entity/sms_status.go.
        on_device_at = CASE WHEN $1::varchar IN ('on_device', 'sent', 'send_error', 'delivered', 'delivery_error')
                             THEN COALESCE(u.on_device_at, NOW()) ELSE u.on_device_at END,
        sent_at       = CASE WHEN $1::varchar IN ('sent', 'delivered', 'delivery_error')
                             THEN COALESCE(u.sent_at, NOW()) ELSE u.sent_at END
    WHERE u.id = $3 AND u.user_id = $4
    RETURNING u.id, u.user_id, u.message, u.correspondent_phone_number, u.direction, u.status, u.error_message,
        u.requested_device_id, u.assigned_device_id, u.delivery_conn_id, u.device_took_id, u.requested_sim_id, u.sim_took_id, u.created_at, u.updated_at, u.status_at
)
SELECT
    s.id, s.user_id, s.message, s.correspondent_phone_number, s.direction, s.status, s.error_message,
    s.requested_device_id, s.assigned_device_id, s.delivery_conn_id, s.device_took_id, s.requested_sim_id, s.sim_took_id, s.created_at, s.updated_at, s.status_at,
    ds_took.name AS device_took_name,
    s_took.slot AS sim_took_slot
FROM upd s
LEFT JOIN device_settings ds_took ON ds_took.device_id = s.device_took_id AND ds_took.user_id = s.user_id
LEFT JOIN sims s_took ON s_took.id = s.sim_took_id;

-- name: UpdateSmsDeviceTook :one
-- Первый отчёт устройства (обычно on_device) фиксирует SMS за ним — device_took_id ещё
-- NULL, поэтому фиксация разрешается только если SMS этому устройству и была ВЫДАНА
-- (assigned_device_id), иначе чужое устройство могло бы присвоить себе невыданную задачу.
-- Именно assigned_device_id, а не requested_device_id: у ничьей SMS requested_device_id
-- остаётся NULL (это пожелание пользователя, а не выдача), и первый on_device по ней
-- был бы отвергнут.
-- Последующие отчёты (sent/delivered/...) проходят уже по проставленному device_took_id и
-- от текущей выдачи не зависят — взявшее задачу устройство обязано довести её до конца
-- даже после того, как перестало принадлежать этому аккаунту (§19).
--
-- Возвращает обновлённую строку в форме FindSmsByID. Ноль строк — условие не выполнено:
-- SMS этому устройству не выдана.
WITH upd AS (
    UPDATE sms u SET device_took_id = $1, sim_took_id = $2, status = $3, error_message = $4, updated_at = NOW(),
        status_at = CASE WHEN u.status IS DISTINCT FROM $3::varchar THEN sqlc.narg(status_at)::timestamptz ELSE u.status_at END,
        -- Время входа в on_device и sent — как в UpdateSmsStatus.
        on_device_at = CASE WHEN $3::varchar IN ('on_device', 'sent', 'send_error', 'delivered', 'delivery_error')
                             THEN COALESCE(u.on_device_at, NOW()) ELSE u.on_device_at END,
        sent_at       = CASE WHEN $3::varchar IN ('sent', 'delivered', 'delivery_error')
                             THEN COALESCE(u.sent_at, NOW()) ELSE u.sent_at END
    WHERE u.id = $5
      AND (u.device_took_id = $1 OR (u.device_took_id IS NULL AND u.assigned_device_id = $1))
    RETURNING u.id, u.user_id, u.message, u.correspondent_phone_number, u.direction, u.status, u.error_message,
        u.requested_device_id, u.assigned_device_id, u.delivery_conn_id, u.device_took_id, u.requested_sim_id, u.sim_took_id, u.created_at, u.updated_at, u.status_at
)
SELECT
    s.id, s.user_id, s.message, s.correspondent_phone_number, s.direction, s.status, s.error_message,
    s.requested_device_id, s.assigned_device_id, s.delivery_conn_id, s.device_took_id, s.requested_sim_id, s.sim_took_id, s.created_at, s.updated_at, s.status_at,
    ds_took.name AS device_took_name,
    s_took.slot AS sim_took_slot
FROM upd s
LEFT JOIN device_settings ds_took ON ds_took.device_id = s.device_took_id AND ds_took.user_id = s.user_id
LEFT JOIN sims s_took ON s_took.id = s.sim_took_id;

-- name: DeleteSms :exec
DELETE FROM sms WHERE id = $1 AND user_id = $2;

-- name: DeviceHasAnySms :one
-- Проверяется ПОСЛЕ применения unbind-стратегии (см. service.UnbindDevice): для "reassign"
-- стратегия уже обнулила requested_device_id и assigned_device_id у pending SMS, поэтому
-- останется только device_took_id (реальная история отправки). Для "cancel"/"hold" они
-- намеренно не зануляются — их нужно учитывать здесь, иначе устройство будет ошибочно
-- удалено физически, а ON DELETE SET NULL на sms.requested_device_id/assigned_device_id
-- молча превратит cancel/hold обратно в reassign.
SELECT EXISTS(
    SELECT 1 FROM sms
    WHERE device_took_id = $1 OR requested_device_id = $1 OR assigned_device_id = $1
) AS has_any;

-- name: ClearDeviceIDForPendingSms :exec
-- "reassign": SMS должна снова стать ничьей — снимается и пожелание пользователя
-- (requested_device_id), и выдача сервера (assigned_device_id).
UPDATE sms SET requested_device_id = NULL, assigned_device_id = NULL, updated_at = NOW()
WHERE (requested_device_id = $1 OR assigned_device_id = $1) AND user_id = $2 AND status = 'pending';

-- name: CancelPendingSmsForDevice :exec
UPDATE sms SET status = 'canceled', updated_at = NOW(), status_at = NOW()
WHERE (requested_device_id = $1 OR assigned_device_id = $1) AND user_id = $2 AND status = 'pending';

-- name: SimHasAnySms :one
-- Зеркально DeviceHasAnySms: проверяется ПОСЛЕ применения стратегии. sim_took_id — SIM
-- реально использовалась при отправке (история, стратегия её не трогает); requested_sim_id —
-- ещё не отправленная SMS, явно адресованная этой SIM ("cancel"/"hold" намеренно его не
-- зануляют, поэтому такие SMS тоже должны здесь учитываться).
SELECT EXISTS(
    SELECT 1 FROM sms WHERE sim_took_id = $1 OR requested_sim_id = $1
) AS has_any;

-- name: ClearSimIDForPendingSms :exec
UPDATE sms SET requested_sim_id = NULL, updated_at = NOW()
WHERE requested_sim_id = $1 AND user_id = $2 AND status = 'pending';

-- name: CancelPendingSmsForSim :exec
UPDATE sms SET status = 'canceled', updated_at = NOW(), status_at = NOW()
WHERE requested_sim_id = $1 AND user_id = $2 AND status = 'pending';

-- name: FindPendingOwnersAnchoredToDevice :many
-- Триггер 6a (docs/sms-dispatch-design.md §5, §19). Вызывается ИСКЛЮЧИТЕЛЬНО из ветки
-- переиспользования существующей строки devices в BindDeviceByID — у свежесозданного
-- устройства историй чужих SMS быть не может, звать этот запрос там незачем.
-- DISTINCT — заякоренных на устройство SMS у одного бывшего владельца может быть
-- много, будить его проход диспетчера нужно один раз.
SELECT DISTINCT user_id
FROM sms
WHERE direction = 'outgoing'
  AND status = 'pending'
  AND user_id != $2
  AND requested_device_id = $1;

-- name: FindPendingOwnersAnchoredToSim :many
-- Триггер 6b (docs/sms-dispatch-design.md §5, §19). Вызывается из syncSims только для
-- SIM, которой не было на устройстве в предыдущем heartbeat-цикле (см. Task 4) — иначе
-- один и тот же зависший якорь будил бы чужой аккаунт на каждом цикле (~30с).
SELECT DISTINCT user_id
FROM sms
WHERE direction = 'outgoing'
  AND status = 'pending'
  AND user_id != $2
  AND requested_sim_id = $1;

-- name: ListSms :many
SELECT
    s.id, s.user_id, s.message, s.correspondent_phone_number, s.direction, s.status, s.error_message,
    s.requested_device_id, s.assigned_device_id, s.delivery_conn_id, s.device_took_id, s.requested_sim_id, s.sim_took_id, s.created_at, s.updated_at, s.status_at,
    ds_took.name AS device_took_name,
    s_took.slot AS sim_took_slot
FROM sms s
-- По s.user_id — см. FindSmsByID: имя устройства показывается владельцу SMS, из его
-- строки настроек, и LEFT JOIN сохраняет SMS без настроек (тип остаётся nullable).
LEFT JOIN device_settings ds_took ON ds_took.device_id = s.device_took_id AND ds_took.user_id = s.user_id
LEFT JOIN sims s_took ON s_took.id = s.sim_took_id
WHERE s.user_id = @user_id
  AND (@search::text = '' OR s.message ILIKE '%' || @search || '%' OR s.correspondent_phone_number ILIKE '%' || @search || '%')
  AND (@filter_status::text = '' OR s.status = ANY(string_to_array(@filter_status, ',')))
  AND (@filter_direction::text = '' OR s.direction::text = @filter_direction)
  AND (@filter_correspondent_phone::text = '' OR s.correspondent_phone_number ILIKE '%' || @filter_correspondent_phone || '%')
  AND (@filter_device::text = '' OR s.requested_device_id::text = @filter_device
       OR s.assigned_device_id::text = @filter_device
       OR s.device_took_id::text = @filter_device)
  AND (@date_from::timestamp = '0001-01-01' OR s.created_at >= @date_from)
  AND (@date_to::timestamp = '0001-01-01' OR s.created_at <= @date_to)
ORDER BY
    CASE WHEN @sort_desc::bool THEN s.status_at END DESC NULLS LAST,
    CASE WHEN NOT @sort_desc::bool THEN s.status_at END ASC NULLS LAST,
    s.id ASC
LIMIT @page_size OFFSET @page_offset;

-- name: CountSmsByStatus :many
-- Те же фильтры, что у ListSms, кроме статуса: счётчик таба = размер выборки, которую
-- даст этот таб при текущих остальных фильтрах.
SELECT s.status, COUNT(*) AS count
FROM sms s
WHERE s.user_id = @user_id
  AND (@search::text = '' OR s.message ILIKE '%' || @search || '%' OR s.correspondent_phone_number ILIKE '%' || @search || '%')
  AND (@filter_direction::text = '' OR s.direction::text = @filter_direction)
  AND (@filter_correspondent_phone::text = '' OR s.correspondent_phone_number ILIKE '%' || @filter_correspondent_phone || '%')
  AND (@filter_device::text = '' OR s.requested_device_id::text = @filter_device
       OR s.assigned_device_id::text = @filter_device
       OR s.device_took_id::text = @filter_device)
  AND (@date_from::timestamp = '0001-01-01' OR s.created_at >= @date_from)
  AND (@date_to::timestamp = '0001-01-01' OR s.created_at <= @date_to)
GROUP BY s.status;

-- name: FindPendingSmsForDevice :one
SELECT
    s.id, s.user_id, s.message, s.correspondent_phone_number, s.direction, s.status, s.error_message,
    s.requested_device_id, s.assigned_device_id, s.delivery_conn_id, s.device_took_id, s.requested_sim_id, s.sim_took_id, s.created_at, s.updated_at, s.status_at,
    sim.slot AS sim_slot
FROM sms s
LEFT JOIN sims sim ON sim.id = s.requested_sim_id
WHERE s.user_id = $1
  AND s.direction = 'outgoing'
  AND s.status = 'pending'
  AND EXISTS (SELECT 1 FROM device_settings ds
              WHERE ds.device_id = $2 AND ds.user_id = s.user_id AND ds.is_active = true)
  -- Адресация: чего хотел пользователь (requested_device_id/requested_sim_id из §0).
  AND (
    (s.requested_device_id IS NULL AND s.requested_sim_id IS NULL)
    OR s.requested_device_id = $2
    OR (s.requested_sim_id IS NOT NULL AND sim.device_id = $2)
    OR (
      -- "hold": SMS всё ещё прибита к другому устройству, но то устройство сейчас
      -- не принадлежит владельцу этой SMS (отвязано или переехало к другому аккаунту) —
      -- отдаём любому онлайн-устройству этого юзера, как будто она никогда не была адресована.
      s.requested_device_id IS NOT NULL AND s.requested_device_id != $2
      AND NOT EXISTS (SELECT 1 FROM devices pd WHERE pd.id = s.requested_device_id AND pd.user_id = s.user_id)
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
      AND (SELECT ds.queue_capacity FROM device_settings ds
           WHERE ds.device_id = $2 AND ds.user_id = s.user_id) >
          (SELECT COUNT(*) FROM sms o
           WHERE o.assigned_device_id = $2 AND o.status IN ('pending', 'on_device'))
    )
  )
-- id ASC вторичным ключом: при совпадении created_at до микросекунды порядок между
-- такими строками иначе не определён (§3).
ORDER BY s.created_at ASC, s.id ASC
LIMIT 1;

-- name: LockUserDispatch :exec
-- Один проход на аккаунт (§7). Не оптимизация, а требование корректности ротации:
-- её состояние хранится на аккаунт, и два параллельных прохода прочитают одно значение
-- и оба сдвинут его на одну позицию — ход потеряется.
--
-- xact-версия, а не сессионная: снимается сама при COMMIT, ROLLBACK, падении процесса
-- или обрыве соединения — забыть снять невозможно, в пул соединений не протекает.
-- Ключ — 64 бита из самого UUID, а не hashtext: тот даёт 32 бита, и коллизии становятся
-- вероятны уже на десятках тысяч аккаунтов, а коллизия означает, что два несвязанных
-- аккаунта ждут друг друга без причины.
--
-- replace обязателен: в текстовом UUID первые 16 символов содержат дефис, и без него
-- приведение к bit(64) упадёт. В §7 фрагмент приведён без replace — это опечатка дока.
SELECT pg_advisory_xact_lock(('x' || substr(replace($1::text, '-', ''), 1, 16))::bit(64)::bigint);

-- name: FindPendingSmsForUser :many
-- Этап 4 стадии 1 (§7): очередь аккаунта целиком, строго FIFO, ровно столько строк,
-- сколько парк физически способен разложить. LIMIT — сумма ЁМКОСТЕЙ кандидатов, а не их
-- свободных мест: вторая и третья ветки условия ниже возвращают SMS, которые своё место
-- уже занимают, и плата за него превратила бы досылку в прогрессию по «ёмкость минус
-- занято» за проход. Потолок остаётся честным — больше одной SMS на место парк не примет.
-- LIMIT всё ещё может недобрать — в выборку попадают и SMS, чей телефон сейчас офлайн,
-- разместить их некуда, но место в LIMIT они занимают. Остаток доразложится на
-- ближайшем триггере (§7).
--
-- Три ветки условия — §6. Первая: ещё не выдано никому. Вторая: выдано, но в сокет не
-- ушло — телефон об SMS точно не знает, бронь можно пересмотреть без риска дубля.
-- Третья: выдано устройству, которое больше не принадлежит владельцу SMS, — работает и
-- после handed_at, на ней держится деградация hold (§8, §19).
--
-- requested_device_lost и requested_sim_lost различают ТРИ состояния якоря, а не два
-- (см. docs/plans/2026-09-09-hold-strategy-anchors.md): "на месте" (устройство/sim.device_id
-- ведёт к нам, не lost), "в подвесе" (user_id/device_id IS NULL — отвязано/вынута, ещё
-- ничья — тоже не lost, hold ждёт бессрочно) и "ушла другому аккаунту" (ведёт к чужому
-- user_id — lost, но только если u.hold_degrade_to_reassign включён; выключен — тоже
-- ждёт бессрочно). Явная проверка "IS NOT NULL AND != s.user_id" (устройство) и INNER
-- JOIN внутри EXISTS (SIM) одинаково исключают "в подвесе": ни та, ни другая форма не
-- совпадёт, если владельца нет вовсе, EXISTS ложно, lost остаётся false.
--
-- requested_device_lost / requested_sim_lost вычисляются здесь, а не в коде: предикат
-- подбора обязан совпадать с условием фиксации (§8), иначе проход отберёт SMS в SELECT,
-- а UPDATE откажет, и SMS будет молча пропускаться каждым проходом.
SELECT s.id, s.user_id, s.message, s.correspondent_phone_number, s.status,
       s.requested_device_id, s.requested_sim_id, s.assigned_device_id, s.handed_at, s.delivery_conn_id,
       s.created_at, s.updated_at, s.status_at,
       sim.device_id AS requested_sim_device_id,
       sim.slot      AS requested_sim_slot,
       (
           s.requested_device_id IS NOT NULL
           AND EXISTS (
               SELECT 1 FROM devices rd
               WHERE rd.id = s.requested_device_id AND rd.user_id IS NOT NULL AND rd.user_id != s.user_id
           )
           AND u.hold_degrade_to_reassign
       ) AS requested_device_lost,
       (
           s.requested_sim_id IS NOT NULL
           AND EXISTS (
               SELECT 1 FROM sims rs JOIN devices rsd ON rsd.id = rs.device_id
               WHERE rs.id = s.requested_sim_id AND rsd.user_id != s.user_id
           )
           AND u.hold_degrade_to_reassign
       ) AS requested_sim_lost
FROM sms s
JOIN users u ON u.id = s.user_id
LEFT JOIN sims sim ON sim.id = s.requested_sim_id
WHERE s.user_id = $1
  AND s.direction = 'outgoing'
  AND s.status = 'pending'
  AND (
    s.assigned_device_id IS NULL
    OR s.handed_at IS NULL
    OR NOT EXISTS (SELECT 1 FROM devices ad
                   WHERE ad.id = s.assigned_device_id AND ad.user_id = s.user_id)
  )
ORDER BY s.created_at ASC, s.id ASC
LIMIT $2;

-- name: ClaimSmsForDevice :execrows
-- Фиксация выдачи (§8). Замком служит ВЫДАЧА, а не статус: доменный статус остаётся
-- pending до подтверждения от устройства (§1). Условия зеркалят предикат подбора выше
-- (FindPendingSmsForUser) — расхождение означало бы, что проход отберёт SMS в SELECT,
-- а UPDATE откажет, и SMS будет молча пропускаться каждым проходом.
--
-- Обе ветки (device и SIM) зеркалят requested_device_lost/requested_sim_lost тем же
-- трёхсторонним разбором (см. docs/plans/2026-09-09-hold-strategy-anchors.md): "в
-- подвесе" места не освобождает, "ушла другому аккаунту" освобождает только если
-- u.hold_degrade_to_reassign.
--
-- Роль механизма изменилась: пока проходы по аккаунту сериализованы локом (§7), гонки
-- внутри аккаунта нет, и ноль строк означать нечего. Условие остаётся страховкой — на
-- случай пути к выдаче, который лок не взял. Проигранная попытка тихо уступает
-- следующему кандидату по порядку стратегии, без ошибки.
--
-- o.id <> s.id в гейте: если SMS уже выдана этому же телефону и пересматривается по
-- ветке handed_at IS NULL, она сама себя считает занятым местом, и телефон ровно на
-- ёмкости не смог бы перезабрать собственную задачу.
UPDATE sms s
SET assigned_device_id = $1, assigned_at = NOW(), updated_at = NOW()
FROM devices d
JOIN device_settings ds ON ds.device_id = d.id AND ds.user_id = d.user_id,
     users u
WHERE s.id = $2
  AND s.user_id = sqlc.arg(user_id)
  AND d.online_conn_id = sqlc.arg(conn_id)
  AND d.is_online AND d.status = 'ready' AND ds.is_active
  AND EXISTS (SELECT 1 FROM instances i WHERE i.id = d.online_instance_id AND i.last_seen_at > NOW() - INTERVAL '45 seconds')
  AND s.status = 'pending'
  AND d.id = $1
  AND d.user_id = s.user_id
  -- u.id = s.user_id живёт в WHERE, а не в JOIN ON: Postgres не видит цель UPDATE (s)
  -- внутри explicit JOIN условия соседнего FROM-элемента.
  AND u.id = s.user_id
  AND (s.requested_device_id IS NULL
       OR s.requested_device_id = $1
       OR (EXISTS (SELECT 1 FROM devices rd
                   WHERE rd.id = s.requested_device_id AND rd.user_id IS NOT NULL AND rd.user_id != s.user_id)
           AND u.hold_degrade_to_reassign))
  AND (s.requested_sim_id IS NULL
       OR EXISTS (SELECT 1 FROM sims sim WHERE sim.id = s.requested_sim_id AND sim.device_id = $1)
       OR (EXISTS (SELECT 1 FROM sims rs JOIN devices rsd ON rsd.id = rs.device_id
                   WHERE rs.id = s.requested_sim_id AND rsd.user_id != s.user_id)
           AND u.hold_degrade_to_reassign))
  AND (
    s.assigned_device_id IS NULL
    OR s.handed_at IS NULL
    OR NOT EXISTS (SELECT 1 FROM devices ad
                   WHERE ad.id = s.assigned_device_id AND ad.user_id = s.user_id)
  )
  AND ds.queue_capacity > (SELECT COUNT(*) FROM sms o
                          WHERE o.assigned_device_id = $1 AND o.id <> s.id
                            AND o.status IN ('pending', 'on_device'));

-- name: LockDeliveryDevice :one
SELECT d.id FROM devices d
WHERE d.id = sqlc.arg(device_id) AND d.user_id = sqlc.arg(user_id)
 AND d.is_online AND d.status = 'ready' AND d.online_conn_id = sqlc.arg(conn_id)
 AND EXISTS (SELECT 1 FROM instances i WHERE i.id = d.online_instance_id
             AND i.last_seen_at > NOW() - INTERVAL '45 seconds')
FOR SHARE OF d;

-- name: ReserveSmsDelivery :execrows
UPDATE sms s SET handed_at = COALESCE(s.handed_at, NOW()),
 delivery_conn_id = sqlc.arg(conn_id), updated_at = NOW()
FROM devices d
WHERE s.id = sqlc.arg(sms_id) AND s.assigned_device_id = d.id
 AND d.id = sqlc.arg(device_id) AND s.user_id = d.user_id AND d.user_id = sqlc.arg(user_id)
 AND d.is_online AND d.status = 'ready' AND d.online_conn_id = sqlc.arg(conn_id)
 AND s.status = 'pending' AND s.delivery_conn_id IS DISTINCT FROM sqlc.arg(conn_id);

-- name: FindDeliveryDevices :many
SELECT DISTINCT d.id FROM devices d
JOIN sms s ON s.assigned_device_id = d.id AND s.user_id = d.user_id
JOIN instances i ON i.id = d.online_instance_id
WHERE d.user_id = sqlc.arg(user_id) AND d.is_online AND d.status = 'ready'
 AND d.online_conn_id IS NOT NULL AND i.last_seen_at > NOW() - INTERVAL '45 seconds'
 AND s.status = 'pending' AND s.delivery_conn_id IS DISTINCT FROM d.online_conn_id;

-- name: FindSmsDeliveryForDevice :many
SELECT s.id, s.user_id, s.message, s.correspondent_phone_number, s.status,
 s.requested_device_id, s.requested_sim_id, s.assigned_device_id, s.handed_at, s.delivery_conn_id,
 s.created_at, s.updated_at, s.status_at, sim.slot AS requested_sim_slot
FROM sms s
JOIN devices d ON d.id = s.assigned_device_id AND s.user_id = d.user_id
JOIN instances i ON i.id = d.online_instance_id
LEFT JOIN sims sim ON sim.id = s.requested_sim_id
WHERE d.id = sqlc.arg(device_id) AND d.user_id = sqlc.arg(user_id)
 AND d.is_online AND d.status = 'ready' AND d.online_conn_id = sqlc.arg(conn_id)
 AND i.last_seen_at > NOW() - INTERVAL '45 seconds'
 AND s.status = 'pending' AND s.delivery_conn_id IS DISTINCT FROM d.online_conn_id
ORDER BY s.created_at, s.id;

-- name: CountIncomingForPeriod :one
-- since = 0001-01-01 — «всё время». Идёт по частичному индексу idx_sms_incoming_user_created.
SELECT COUNT(*) FROM sms
WHERE user_id = sqlc.arg(user_id)
  AND direction = 'incoming'
  AND created_at >= sqlc.arg(since)::timestamptz;

-- name: CountOutgoingForPeriod :one
-- Плитки исходящих дашборда панели одним проходом. *_now — сколько исходящих SMS в статусе
-- сейчас; *_passed и терминальные — сколько вошло в статус с since. Время входа: pending —
-- created_at, on_device и sent — on_device_at и sent_at, терминальные — updated_at
-- (переход из терминального отклоняет CanTransition, остальные запросы трогают только
-- pending — строку больше ничто не меняет). since = 0001-01-01 — «всё время»: NULL >= since
-- ложно, непройденные статусы отсекаются сами. Входящие считает CountIncomingForPeriod: у них
-- свой жизненный цикл, не связанный с исходящим.
-- Порядок колонок совпадает с полями service.OutgoingCounters: репозиторий конвертирует
-- строку в него напрямую.
-- name: GetOutgoingSmsStats :one
SELECT
  cur.pending_now, cur.on_device_now, snt.sent_now,
  c.pending_passed, p.on_device_passed, s.sent_passed,
  u.canceled, u.delivered, u.send_error, u.delivery_error
FROM
  (SELECT COUNT(*) FILTER (WHERE status = 'pending')    AS pending_now,
          COUNT(*) FILTER (WHERE status = 'on_device') AS on_device_now
     FROM sms
    WHERE user_id = sqlc.arg(user_id)::uuid AND direction = 'outgoing'
      AND status IN ('pending', 'on_device')) cur,
  (SELECT COUNT(*) AS sent_now
     FROM sms
    WHERE user_id = sqlc.arg(user_id)::uuid AND direction = 'outgoing' AND status = 'sent') snt,
  (SELECT COUNT(*) AS pending_passed
     FROM sms
    WHERE user_id = sqlc.arg(user_id)::uuid AND direction = 'outgoing'
      AND created_at >= sqlc.arg(since)::timestamptz) c,
  (SELECT COUNT(*) AS on_device_passed
     FROM sms
    WHERE user_id = sqlc.arg(user_id)::uuid AND direction = 'outgoing'
      AND on_device_at >= sqlc.arg(since)::timestamptz) p,
  (SELECT COUNT(*) AS sent_passed
     FROM sms
    WHERE user_id = sqlc.arg(user_id)::uuid AND direction = 'outgoing'
      AND sent_at >= sqlc.arg(since)::timestamptz) s,
  (SELECT COUNT(*) FILTER (WHERE status = 'canceled')       AS canceled,
          COUNT(*) FILTER (WHERE status = 'delivered')      AS delivered,
          COUNT(*) FILTER (WHERE status = 'send_error')     AS send_error,
          COUNT(*) FILTER (WHERE status = 'delivery_error') AS delivery_error
     FROM sms
    WHERE user_id = sqlc.arg(user_id)::uuid AND direction = 'outgoing'
      AND updated_at >= sqlc.arg(since)::timestamptz) u;

-- name: CreateIncomingSmsBatch :many
-- :many + RETURNING *, а не :exec: вебхукам (Task 6) нужно по одному sms:received
-- на каждую созданную запись, а не только признак "что-то создалось".
INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, device_took_id, sim_took_id, status_at)
SELECT sqlc.arg(user_id)::uuid,
       unnest(sqlc.arg(messages)::text[]),
       unnest(sqlc.arg(phone_numbers)::text[]),
       'incoming',
       'received',
       sqlc.arg(device_took_id)::uuid,
       NULLIF(unnest(sqlc.arg(sim_took_ids)::text[]), '')::uuid,
       NULLIF(unnest(sqlc.arg(status_ats)::text[]), '')::timestamptz
RETURNING id, user_id, message, correspondent_phone_number, direction, status, error_message, requested_device_id, assigned_device_id, delivery_conn_id, device_took_id, requested_sim_id, sim_took_id, created_at, updated_at, status_at;

-- name: LockSmsForWebhook :one
SELECT id FROM sms WHERE id = @id AND user_id = @user_id FOR UPDATE;
