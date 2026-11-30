-- name: FindAllDevicesByUserID :many
SELECT d.*,
  ds.name, ds.is_active, ds.default_sim_id, ds.queue_capacity, ds.balancer_weight,
  (SELECT COUNT(*) FROM sms s
   WHERE s.assigned_device_id = d.id AND s.status IN ('pending', 'on_device'))::int AS queue,
  -- Адресовано этому телефону (requested_device_id = d.id), но гейт ещё не назначил место
  -- (assigned_device_id IS NULL) — реальный бэклог сверх того, что уже "занято".
  -- assigned_device_id для такой SMS не может стать ЧУЖИМ, пока устройство d.id
  -- принадлежит владельцу этой SMS (см. FindPendingSmsForDevice — единственный путь
  -- переназначения чужому требует, чтобы исходное устройство уже не принадлежало
  -- владельцу), поэтому "не назначено" здесь однозначно и не пересекается с queue.
  (SELECT COUNT(*) FROM sms s
   WHERE s.requested_device_id = d.id AND s.assigned_device_id IS NULL AND s.status = 'pending')::int AS backlog
FROM devices d
JOIN device_settings ds ON ds.device_id = d.id AND ds.user_id = d.user_id
WHERE d.user_id = $1
ORDER BY d.created_at DESC;

-- name: ListDevicesPage :many
-- Страница таблицы «Устройства»: online сверху, внутри — новые выше. Колонки и их порядок
-- совпадают с FindAllDevicesByUserID: репозиторий приводит строку к её типу и маппит одной
-- функцией. Поиск — подстрока имени или short id без учёта регистра; strpos, а не LIKE,
-- чтобы % и _ из запроса не стали шаблоном.
SELECT d.*,
  ds.name, ds.is_active, ds.default_sim_id, ds.queue_capacity, ds.balancer_weight,
  (SELECT COUNT(*) FROM sms s
   WHERE s.assigned_device_id = d.id AND s.status IN ('pending', 'on_device'))::int AS queue,
  (SELECT COUNT(*) FROM sms s
   WHERE s.requested_device_id = d.id AND s.assigned_device_id IS NULL AND s.status = 'pending')::int AS backlog
FROM devices d
JOIN device_settings ds ON ds.device_id = d.id AND ds.user_id = d.user_id
WHERE d.user_id = sqlc.arg(user_id)
  AND CASE sqlc.arg(status)::text
        WHEN 'online'   THEN d.is_online
        WHEN 'offline'  THEN NOT d.is_online
        WHEN 'active'   THEN ds.is_active
        WHEN 'inactive' THEN NOT ds.is_active
        ELSE true
      END
  AND (sqlc.arg(search)::text = '' OR strpos(lower(ds.name || ' ' || d.short_id), lower(sqlc.arg(search)::text)) > 0)
ORDER BY d.is_online DESC, d.created_at DESC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: CountDevicesByStatus :one
-- Счётчики вкладок таблицы «Устройства» с тем же поиском, что у страницы.
SELECT
  COUNT(*)::int                                 AS all_count,
  COUNT(*) FILTER (WHERE d.is_online)::int      AS online,
  COUNT(*) FILTER (WHERE NOT d.is_online)::int  AS offline,
  COUNT(*) FILTER (WHERE ds.is_active)::int     AS active,
  COUNT(*) FILTER (WHERE NOT ds.is_active)::int AS inactive
FROM devices d
JOIN device_settings ds ON ds.device_id = d.id AND ds.user_id = d.user_id
WHERE d.user_id = sqlc.arg(user_id)
  AND (sqlc.arg(search)::text = '' OR strpos(lower(ds.name || ' ' || d.short_id), lower(sqlc.arg(search)::text)) > 0);

-- name: ListDashboardDevices :many
-- Телефоны дашборда: больше очередь — выше; при равной очереди online выше, а среди online
-- меньше заряд — выше (его скоро ставить на зарядку). У offline заряд устарел и не
-- сравнивается. Равные — новые выше, чтобы строки не прыгали между запросами.
-- queue в ORDER BY — имя выходной колонки. Колонки — как у FindAllDevicesByUserID.
SELECT d.*,
  ds.name, ds.is_active, ds.default_sim_id, ds.queue_capacity, ds.balancer_weight,
  (SELECT COUNT(*) FROM sms s
   WHERE s.assigned_device_id = d.id AND s.status IN ('pending', 'on_device'))::int AS queue,
  (SELECT COUNT(*) FROM sms s
   WHERE s.requested_device_id = d.id AND s.assigned_device_id IS NULL AND s.status = 'pending')::int AS backlog
FROM devices d
JOIN device_settings ds ON ds.device_id = d.id AND ds.user_id = d.user_id
WHERE d.user_id = sqlc.arg(user_id)
ORDER BY queue DESC, d.is_online DESC, CASE WHEN d.is_online THEN d.battery END ASC, d.created_at DESC
LIMIT sqlc.arg(page_size)::int;

-- name: FindDeviceByID :one
SELECT d.*,
  ds.name, ds.is_active, ds.default_sim_id, ds.queue_capacity, ds.balancer_weight,
  (SELECT COUNT(*) FROM sms s
   WHERE s.assigned_device_id = d.id AND s.status IN ('pending', 'on_device'))::int AS queue,
  (SELECT COUNT(*) FROM sms s
   WHERE s.requested_device_id = d.id AND s.assigned_device_id IS NULL AND s.status = 'pending')::int AS backlog
FROM devices d
JOIN device_settings ds ON ds.device_id = d.id AND ds.user_id = d.user_id
WHERE d.id = $1 AND d.user_id = $2
LIMIT 1;

-- name: FindDeviceByIDRaw :one
-- Без фильтра по владельцу (auth-пути, PushConfig), поэтому устройство может быть
-- отвязанным — LEFT JOIN, иначе строка устройства пропала бы вместе с настройками.
-- Значения-заглушки повторяют DEFAULT'ы device_settings: у отвязанного устройства
-- настроек нет, и единственный их потребитель (PushConfig) на user_id = NULL выходит
-- раньше, чем смотрит на эти поля.
SELECT d.*,
  COALESCE(ds.name, '')::varchar        AS name,
  COALESCE(ds.is_active, true)::boolean AS is_active,
  ds.default_sim_id,
  COALESCE(ds.queue_capacity, 30)::int  AS queue_capacity,
  COALESCE(ds.balancer_weight, 1)::int  AS balancer_weight
FROM devices d
LEFT JOIN device_settings ds ON ds.device_id = d.id AND ds.user_id = d.user_id
WHERE d.id = $1
LIMIT 1;

-- name: UpdateDeviceSettings :exec
-- clear_default_sim — отдельный явный флаг, а не просто NULL в default_sim_id: COALESCE не
-- может отличить "поле не прислали, не трогать" от "прислали null, очистить" (оба на входе
-- SQL NULL). Флаг снимает эту неоднозначность.
UPDATE device_settings
SET is_active = COALESCE(sqlc.narg('is_active'), is_active),
    default_sim_id = CASE
        WHEN sqlc.arg('clear_default_sim')::bool THEN NULL
        ELSE COALESCE(sqlc.narg('default_sim_id'), default_sim_id)
    END,
    name = COALESCE(sqlc.narg('name'), name),
    queue_capacity = COALESCE(sqlc.narg('queue_capacity'), queue_capacity),
    balancer_weight = COALESCE(sqlc.narg('balancer_weight'), balancer_weight)
WHERE device_id = $1 AND user_id = $2;

-- name: DeleteDevice :exec
DELETE FROM devices WHERE id = $1 AND user_id = $2;

-- name: CreateDevice :one
-- name больше не колонка devices — он уезжает в device_settings отдельным вызовом
-- ProvisionDeviceSettings сразу после создания строки железа.
INSERT INTO devices (user_id, short_id, android_id)
VALUES ($1, $2, $3)
RETURNING *;

-- name: ProvisionDeviceSettings :exec
-- Заводит настройки для пары, если их ещё нет. ON CONFLICT DO NOTHING несёт всю
-- семантику восстановления: строка от прежнего владения этим же аккаунтом уцелела —
-- она и остаётся, ничего не перезатирается; строки нет — берётся слепок аккаунта.
--
-- Одним запросом, а не парой "проверить-и-вставить": две параллельные привязки одного
-- телефона иначе гонятся за право вставить строку, и проигравшая падает на PK.
--
-- LEFT JOIN от users, а не FROM user_device_defaults: слепок необязателен, и без
-- внешнего джойна у пользователя без слепка запрос не вставил бы вообще ничего,
-- оставив устройство без настроек. Значения в COALESCE обязаны совпадать с DEFAULT'ами
-- user_device_defaults — это то же «по умолчанию», просто выраженное для случая, когда
-- строки слепка нет.
INSERT INTO device_settings (device_id, user_id, name, is_active, queue_capacity, balancer_weight)
SELECT $1, $2, $3,
       COALESCE(udd.is_active, true),
       COALESCE(udd.queue_capacity, 30),
       COALESCE(udd.balancer_weight, 1)
FROM users u
LEFT JOIN user_device_defaults udd ON udd.user_id = u.id
WHERE u.id = $2
ON CONFLICT (device_id, user_id) DO NOTHING;

-- name: UpdateDeviceHeartbeat :one
-- is_online здесь не меняется: в online ведёт один путь — SetDeviceOnline при подключении
-- сокета. Текущее значение возвращается, чтобы сервис заметил рассинхрон «сокет жив, а в
-- БД устройство offline» и разорвал соединение (DeviceService.UpdateHeartbeat).
UPDATE devices
SET battery         = $2,
    is_charging     = $3,
    agent_version   = COALESCE($4, agent_version),
    android_version = COALESCE($5, android_version),
    last_online_at  = NOW()
WHERE id = $1
RETURNING is_online;

-- name: SetDeviceOnline :exec
UPDATE devices
SET status = 'syncing', is_online = true, online_conn_id = $2, online_instance_id = $3, last_online_at = NOW()
WHERE id = $1;

-- name: SetDeviceOffline :execrows
-- Снятие онлайна условно по идентичности соединения: read-loop умирающего сокета на
-- одном инстансе не должен гасить устройство, которое уже переподключилось к другому.
-- last_online_at намеренно не трогается — поле означает «когда устройство последний раз
-- было в сети», а не «когда мы это заметили».
UPDATE devices
SET is_online = false, online_conn_id = NULL, online_instance_id = NULL
WHERE id = $1 AND online_conn_id = $2;

-- name: GetDeviceStatsSummary :one
WITH dev AS (
  SELECT id, is_online FROM devices WHERE user_id = $1::uuid
)
SELECT
  (SELECT count(*) FROM dev)::int AS total,
  (SELECT count(*) FROM dev WHERE is_online)::int AS online,
  (SELECT count(*)
     FROM sms s
     JOIN dev ON dev.id = s.assigned_device_id
    WHERE s.status IN ('pending', 'on_device'))::int AS total_queue,
  (SELECT count(*)
     FROM sms s
     JOIN dev ON dev.id = s.requested_device_id
    WHERE s.assigned_device_id IS NULL
      AND s.status = 'pending')::int AS total_backlog,
  (SELECT count(*)
     FROM sms s
     LEFT JOIN devices rd  ON rd.id  = s.requested_device_id AND rd.user_id = $1::uuid
     LEFT JOIN sims rs     ON rs.id  = s.requested_sim_id
     LEFT JOIN devices rsd ON rsd.id = rs.device_id AND rsd.user_id = $1::uuid
    WHERE s.user_id = $1::uuid
      AND s.direction = 'outgoing'
      AND s.status = 'pending'
      AND ((s.requested_device_id IS NOT NULL AND rd.id  IS NULL)
        OR (s.requested_sim_id    IS NOT NULL AND rsd.id IS NULL)))::int AS held_backlog;

-- name: GetMinBatteryDevice :one
SELECT d.id, ds.name, d.battery::int AS battery FROM devices d
JOIN device_settings ds ON ds.device_id = d.id AND ds.user_id = d.user_id
WHERE d.user_id = $1
ORDER BY d.battery ASC
LIMIT 1;

-- name: FindDeviceByAndroidID :one
-- Ищется в bind до того, как известен владелец: устройство может быть отвязано или
-- принадлежать другому аккаунту — LEFT JOIN по той же причине, что в FindDeviceByIDRaw.
SELECT d.*,
  COALESCE(ds.name, '')::varchar        AS name,
  COALESCE(ds.is_active, true)::boolean AS is_active,
  ds.default_sim_id,
  COALESCE(ds.queue_capacity, 30)::int  AS queue_capacity,
  COALESCE(ds.balancer_weight, 1)::int  AS balancer_weight,
  (SELECT COUNT(*) FROM sms s
   WHERE s.assigned_device_id = d.id AND s.status IN ('pending', 'on_device'))::int AS queue,
  (SELECT COUNT(*) FROM sms s
   WHERE s.requested_device_id = d.id AND s.assigned_device_id IS NULL AND s.status = 'pending')::int AS backlog
FROM devices d
LEFT JOIN device_settings ds ON ds.device_id = d.id AND ds.user_id = d.user_id
WHERE d.android_id = $1
LIMIT 1;

-- name: SetDeviceOwner :exec
UPDATE devices SET user_id = $2 WHERE id = $1;

-- name: GetDeviceUserID :one
SELECT user_id FROM devices WHERE id = $1;

-- name: FindBalancerCandidates :many
-- Этапы 2+3 стадии 1 (§7): кандидаты и их нагрузка одним запросом — queue приходит той
-- же строкой, что и ёмкость, разделять значило бы два запроса вместо одного.
--
-- Источник — БД, а не hub.ConnectedDevicesForUser: тот process-local map, и если
-- устройства аккаунта разбросаны по инстансам, покажет только часть парка (§7).
--
-- d.* целиком, а не выбранные колонки: строка маппится в обычный entity.Device, который
-- и уходит в стратегию (см. balancer.Balancer). Набор оснований для решения у каждой
-- стратегии свой, и урезать его заранее значило бы расширять запрос под каждую новую.
-- Настройки (is_active, вес, ёмкость) приезжают той же строкой из device_settings —
-- джойн по текущему владельцу, тому же, по которому уже фильтрует WHERE.
--
-- queue — та же метрика, что у гейта §2 (выдано и не отчитано sent/send_error), и тот же
-- подзапрос, что в FindAllDevicesByUserID. backlog здесь не нужен: он про адресованные,
-- ещё не назначенные SMS, а их проход и так увидит в очереди аккаунта.
--
-- ORDER BY id: порядок обхода round_robin задан id (§4). Отсортировать здесь дешевле,
-- чем в каждом проходе. Ключ — именно id, а не name: name ничем не ограничен (уникального
-- индекса на (user_id, name) нет) и редактируется, а одинаковые имена вешали круг —
-- закладка «первый строго после якоря» не находила второго тёзку никогда.
SELECT d.*,
  ds.name, ds.is_active, ds.default_sim_id, ds.queue_capacity, ds.balancer_weight,
  (SELECT COUNT(*) FROM sms s
   WHERE s.assigned_device_id = d.id
     AND s.status IN ('pending', 'on_device'))::int AS queue
FROM devices d
JOIN device_settings ds ON ds.device_id = d.id AND ds.user_id = d.user_id
WHERE d.user_id = $1 AND d.is_online = true AND ds.is_active = true
  AND d.status = 'ready' AND d.online_conn_id IS NOT NULL
  AND EXISTS (
    SELECT 1 FROM instances i
    WHERE i.id = d.online_instance_id AND i.last_seen_at > NOW() - INTERVAL '45 seconds'
  )
ORDER BY d.id ASC;

-- name: FindDeviceWebhookInfo :one
SELECT d.id, d.user_id, d.short_id, d.status, d.online_conn_id, COALESCE(ds.name, '')::text AS name,
       ds.default_sim_id, d.agent_version, d.android_version
FROM devices d LEFT JOIN device_settings ds
ON ds.device_id = d.id AND ds.user_id = d.user_id
WHERE d.id = @id;

-- name: LockDeviceForWebhook :one
SELECT id FROM devices WHERE id = @id FOR UPDATE;

-- name: MarkDeviceReady :execrows
UPDATE devices SET status = 'ready'
WHERE id = sqlc.arg(device_id) AND user_id = sqlc.arg(user_id)
 AND online_conn_id = sqlc.arg(conn_id) AND online_instance_id = sqlc.arg(instance_id)
 AND is_online AND status = 'syncing';

-- name: LockReadyDevice :one
SELECT d.id FROM devices d
JOIN device_settings ds ON ds.device_id = d.id AND ds.user_id = d.user_id
WHERE d.id = sqlc.arg(device_id) AND d.user_id = sqlc.arg(user_id)
 AND d.online_conn_id = sqlc.arg(conn_id)
 AND d.is_online AND d.status = 'ready' AND ds.is_active
 AND EXISTS (SELECT 1 FROM instances i WHERE i.id = d.online_instance_id
  AND i.last_seen_at > NOW() - INTERVAL '45 seconds')
FOR SHARE OF d;
