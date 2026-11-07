# База данных SMS Gateway

**Актуализировано:** 08.11.2026

**Схема:** миграции `000001`–`000050`

**СУБД:** PostgreSQL 16; расширения `pg_cron`, `pg_stat_statements`

**SQL-инструменты:** sqlc (генерация запросов), golang-migrate (миграции)

Документ описывает текущую схему `public` и её использование сервером. Источник структуры — [миграции](../backend/db/migrations/), поведения — [SQL-запросы](../backend/internal/infra/outbound/postgres/queries/) и сервисы backend. Структура дополнительно сверена с каталогом локальной БД на версии `50`, `dirty = false`.

## Обозначения

`PK` — первичный ключ, `FK` — внешний ключ, `UK` — уникальный ключ. В колонке «NULL» указано, допускается ли отсутствие значения. `timestamp` означает время без часового пояса, `timestamptz` — время с часовым поясом. «—» в значении по умолчанию означает отсутствие DEFAULT в БД: значение при необходимости задаёт приложение.

UUID-первичные ключи `id` по умолчанию создаются через `gen_random_uuid()`. Составные ключи и ключи-ссылки указаны отдельно. Первичные и уникальные ограничения создают собственные индексы; дополнительные индексы перечислены в конце документа.

## Таблицы

### users — Пользователи

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | uuid (PK) | нет | `gen_random_uuid()` | Идентификатор пользователя |
| `email` | varchar(255) (UK) | нет | — | Уникальный email |
| `created_at` | timestamp | нет | `now()` | Дата регистрации |
| `unbind_pending_sms_strategy` | text | нет | `'reassign'::text` | Стратегия для ожидающих SMS при отвязке устройства/SIM: `reassign`, `cancel`, `hold` |
| `balancer_strategy` | text | нет | `'least_loaded'::text` | Алгоритм распределения SMS между устройствами |
| `hold_degrade_to_reassign` | boolean | нет | `true` | Разрешает перераспределение при стратегии `hold`, если запрошенное устройство или SIM перешло другому аккаунту |

Допустимые `balancer_strategy`: `random`, `least_loaded`, `round_robin`, `weighted_round_robin`, `smooth_weighted_round_robin` (CHECK `users_balancer_strategy_valid`). Значения `unbind_pending_sms_strategy` проверяет приложение; отдельного CHECK в БД нет.

### otp_sessions — Сессии OTP-авторизации

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | uuid (PK) | нет | `gen_random_uuid()` | Идентификатор OTP-сессии |
| `user_id` | uuid (FK → users.id) | нет | — | Пользователь |
| `code_hash` | varchar(255) | нет | — | Хеш OTP-кода (bcrypt) |
| `expires_at` | timestamp | нет | — | Срок действия кода: 2 минуты от создания |
| `created_at` | timestamp | нет | `now()` | Время создания |
| `attempts` | integer | нет | `0` | Число использованных попыток проверки |

Прежнее имя таблицы — `otp_codes`; переименование выполнено миграцией `000029`. Сервис ограничивает проверку пятью попытками. Потребление попытки атомарно; успешная проверка удаляет OTP-сессию.

### sessions — Сессии пользователей

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | uuid (PK) | нет | `gen_random_uuid()` | Идентификатор сессии |
| `user_id` | uuid (FK → users.id) | нет | — | Пользователь |
| `token_hash` | varchar(64) | нет | — | Уникальный SHA-256-хеш токена в hex |
| `expires_at` | timestamp | нет | — | Срок действия сессии |
| `created_at` | timestamp | нет | `now()` | Время создания |

Скользящий срок действия — 30 дней. При проверке сессии сервис асинхронно продлевает её до текущего времени + 30 дней, если с предыдущего продления прошло больше часа. Это не запись при каждом запросе.

### device_binding_sessions — Сессии привязки устройств

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | uuid (PK) | нет | `gen_random_uuid()` | Идентификатор сессии в ссылке привязки |
| `user_id` | uuid (FK → users.id) | нет | — | Пользователь |
| `expires_at` | timestamp | нет | — | Срок действия ссылки: 10 минут |
| `created_at` | timestamp | нет | `now()` | Время создания |
| `bound_device_id` | uuid (FK → devices.id) | да | — | Привязавшееся устройство; NULL — привязка ещё не выполнена |

Использованная ссылка хранит результат в `bound_device_id`. У этой колонки нет UNIQUE: одно устройство может фигурировать в нескольких сессиях привязки. Неиспользованные истёкшие строки удаляет cron; использованные сохраняются ещё час после `expires_at`.

### devices — Устройства

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | uuid (PK) | нет | `gen_random_uuid()` | Идентификатор физического устройства |
| `user_id` | uuid (FK → users.id) | да | — | Текущий владелец; NULL — устройство отвязано |
| `battery` | integer | нет | `0` | Последний уровень заряда (%) |
| `is_charging` | boolean | нет | `false` | Признак зарядки |
| `is_online` | boolean | нет | `false` | Признак активного WS-соединения |
| `last_online_at` | timestamp | да | — | Время последнего обновления активности |
| `created_at` | timestamp | нет | `now()` | Время создания записи |
| `short_id` | varchar(8) (UK) | нет | — | Уникальный короткий идентификатор |
| `agent_version` | varchar(32) | да | — | Версия мобильного агента |
| `android_version` | varchar(32) | да | — | Версия Android |
| `android_id` | text | да | — | Идентификатор Android для распознавания устройства при перепривязке |
| `online_conn_id` | uuid | да | — | Идентификатор текущего WS-соединения |
| `online_instance_id` | text | да | — | Идентификатор сервера, держащего сокет; внешний ключ отсутствует |

Запись представляет физическое устройство и может переживать отвязку. Имя, активность, ёмкость очереди и вес находятся в `device_settings`, токен — в `device_sessions`, SIM — в `sims`.

CHECK `devices_online_consistent` требует `is_online = (online_conn_id IS NOT NULL)`. Подключение сокета устанавливает онлайн, закрытие соединения и очистка мёртвых инстансов снимают его; heartbeat устройства этот флаг не включает. `online_instance_id` логически указывает на `instances.id`, но FOREIGN KEY не объявлен.

`android_id` уникален только для ненулевых значений, отличных от известного неуникального `9774d56d682e549c`; это условие частичного индекса, а не запрет такого значения.

### device_sessions — Сессии устройств

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | uuid (PK) | нет | `gen_random_uuid()` | Идентификатор сессии |
| `device_id` | uuid (FK → devices.id) | нет | — | Устройство |
| `user_id` | uuid (FK → users.id) | нет | — | Аккаунт, выдавший токен |
| `token_hash` | varchar(64) | нет | — | Уникальный SHA-256-хеш токена устройства в hex |
| `created_at` | timestamp | нет | `now()` | Время выдачи/обновления токена |

UNIQUE `(device_id, user_id)` допускает одну сессию на пару «устройство — аккаунт». Повторная привязка к той же паре обновляет токен и `created_at`. Колонки `expires_at` нет: срок жизни не задан схемой. Токен передаётся устройством в заголовке `X-Device-Token`; сервис отдельно учитывает текущего владельца устройства.

### device_settings — Настройки устройства для аккаунта

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `device_id` | uuid (PK, FK → devices.id) | нет | — | Устройство |
| `user_id` | uuid (PK, FK → users.id) | нет | — | Владелец настроек |
| `name` | varchar(255) | нет | — | Имя устройства в панели |
| `is_active` | boolean | нет | `true` | Разрешена ли отправка SMS |
| `default_sim_id` | uuid (FK → sims.id) | да | — | SIM по умолчанию; NULL — автоматический выбор |
| `queue_capacity` | integer | нет | `30` | Ёмкость очереди: от 1 до 200 |
| `balancer_weight` | integer | нет | `1` | Вес балансировки: от 1 до 100 |
| `created_at` | timestamp | нет | `now()` | Время создания пары |

Составной PK — `(device_id, user_id)`. Настройки сохраняются при отвязке и восстанавливаются для прежнего аккаунта; для нового аккаунта создаётся отдельная строка. Физическое удаление устройства или пользователя удаляет настройки каскадом.

`default_sim_id` ссылается на идентификатор SIM, а не на номер слота. При удалении SIM ссылка обнуляется. UNIQUE на `default_sim_id` нет. Диапазоны ёмкости и веса закреплены CHECK-ограничениями.

### user_device_defaults — Настройки новых устройств

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `user_id` | uuid (PK, FK → users.id) | нет | — | Пользователь |
| `is_active` | boolean | нет | `true` | Активность нового устройства |
| `queue_capacity` | integer | нет | `30` | Ёмкость очереди нового устройства: от 1 до 200 |
| `balancer_weight` | integer | нет | `1` | Вес нового устройства: от 1 до 100 |

Строка необязательна: при её отсутствии новые настройки создаются с `is_active = true`, `queue_capacity = 30`, `balancer_weight = 1`. Имя приходит от устройства, SIM по умолчанию сюда не входит. Оба числовых диапазона закреплены CHECK-ограничениями.

### sims — SIM-карты

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | uuid (PK) | нет | `gen_random_uuid()` | Идентификатор SIM, сохраняемый при перемещении |
| `device_id` | uuid (FK → devices.id) | да | — | Текущее устройство; NULL — SIM освобождена |
| `slot` | integer | да | — | Последний известный слот (нумерация с нуля); может сохраняться после освобождения |
| `operator` | text | нет | `''::text` | Название оператора |
| `carrier_id` | integer | да | — | Android carrier ID оператора |
| `phone_number` | text | да | — | Глобально уникальный известный номер телефона |

Владение определяется через `sims.device_id → devices.user_id`; колонок `user_id` и `subscription_id` больше нет (миграция `000016`). Известный `phone_number` уникален глобально. Для SIM без номера уникальна пара `(device_id, slot)` при `phone_number IS NULL`.

Heartbeat синхронизирует состав SIM: известный номер позволяет обновить позицию той же записи; без номера используется текущая позиция. Сервис отклоняет захват SIM, пока она прикреплена к устройству другого аккаунта. Для входящих SMS используется та же проверка.

Освобождение обнуляет `device_id`, но не обязательно `slot`: CHECK, связывающего их NULL-значения, нет. Если ссылок из SMS не осталось, сервис может удалить освобождённую SIM; иначе сохраняет запись. При физическом удалении устройства FOREIGN KEY только обнуляет `device_id`.

### sms — SMS-сообщения

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | uuid (PK) | нет | `gen_random_uuid()` | Идентификатор сообщения |
| `user_id` | uuid (FK → users.id) | нет | — | Владелец сообщения |
| `message` | text | нет | — | Текст сообщения |
| `correspondent_phone_number` | varchar(20) | нет | — | Номер собеседника: получатель исходящего или отправитель входящего SMS |
| `direction` | sms_direction | нет | — | Направление: `outgoing` или `incoming` |
| `requested_device_id` | uuid (FK → devices.id) | да | — | Устройство, запрошенное отправителем; не является результатом распределения |
| `device_took_id` | uuid (FK → devices.id) | да | — | Устройство, фактически взявшее исходящее или принявшее входящее SMS |
| `created_at` | timestamp | нет | `now()` | Время создания записи на сервере |
| `updated_at` | timestamp | нет | `now()` | Время последнего изменения записи на сервере |
| `status` | varchar(50) (FK → sms_statuses.name) | нет | — | Текущий статус из справочника |
| `requested_sim_id` | uuid (FK → sims.id) | да | — | SIM, запрошенная отправителем |
| `sim_took_id` | uuid (FK → sims.id) | да | — | SIM, фактически использованная устройством |
| `error_message` | text | да | — | Описание ошибки |
| `assigned_device_id` | uuid (FK → devices.id) | да | — | Устройство, назначенное сервером при распределении |
| `assigned_at` | timestamptz | да | — | Время назначения устройства |
| `handed_at` | timestamptz | да | — | Метка начала передачи устройству; NULL — передача ещё не начата |
| `processing_at` | timestamptz | да | — | Серверное время первого входа в поддерево `processing` |
| `sent_at` | timestamptz | да | — | Серверное время первого входа в поддерево `sent` |
| `status_at` | timestamptz | нет (CHECK) | — | Время события текущего статуса; обязательно через CHECK и BEFORE-триггер |

Разделены пожелание отправителя (`requested_*`), назначение сервера (`assigned_*`) и факт обработки (`*_took_id`). До назначения `assigned_device_id` равен NULL. Метка `handed_at` ставится до передачи в сокет; это не подтверждение получения устройством. Если передача не началась, назначение может быть пересмотрено.

`status_at` хранит момент события, переданный устройством, либо серверное время для серверных переходов. Триггер `ensure_sms_status_at` подставляет `NOW()`, если значение отсутствует; CHECK `sms_status_at_required` запрещает NULL. В каталоге колонка не имеет обычного атрибута NOT NULL, но ограничение эквивалентно по допустимым значениям. Исторические строки заполнены приближёнными временами миграцией `000050`.

`processing_at` и `sent_at` заполняются серверным временем при первом попадании в соответствующее поддерево статусов, в том числе при пропуске промежуточного статуса. `updated_at` отражает синхронизацию записи, а не обязательно момент события.

Список сообщений сортируется по `status_at` в выбранном направлении, затем по `id ASC`; SQL оставляет `NULLS LAST`, хотя актуальная схема NULL уже не допускает. Фильтры периода списка используют `created_at`.

### sms_statuses — Справочник статусов SMS

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `name` | varchar(50) (PK) | нет | — | Уникальное имя статуса |

Статус — строка с FOREIGN KEY на справочник, а не PostgreSQL enum. Enum `sms_direction` определяет только направление.

| Статус | Значение |
|---|---|
| `pending` | Исходящее сообщение ожидает обработки |
| `processing` | Устройство взяло сообщение в обработку |
| `sent` | Устройство сообщило об успешной отправке SMS |
| `send_error` | Ошибка отправки на устройстве |
| `delivered` | Получено подтверждение доставки |
| `delivery_error` | Получена ошибка доставки |
| `canceled` | Ожидающее сообщение отменено |
| `received` | Входящее сообщение сохранено сервером |

Дерево исходящих статусов: `pending → processing → sent → delivered/delivery_error`; от `pending` также возможен `canceled`, от `processing` — `send_error`. Сервис допускает продвижение сразу к достижимому последующему статусу. Входящее сообщение имеет терминальный статус `received`. Правила переходов задаёт `internal/entity/sms_status.go`; FOREIGN KEY проверяет только наличие имени в справочнике.

### api_keys — API-ключи

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | uuid (PK) | нет | `gen_random_uuid()` | Идентификатор ключа |
| `user_id` | uuid (FK → users.id) | нет | — | Владелец |
| `name` | varchar(255) | нет | — | Название ключа |
| `key_hash` | varchar(64) | нет | — | Уникальный SHA-256-хеш ключа в hex |
| `is_active` | boolean | нет | `true` | Разрешено ли использование ключа |
| `created_at` | timestamp | нет | `now()` | Время создания |
| `last_used_at` | timestamptz | да | — | Время последнего использования |

Открытый ключ в таблице не хранится. Для проверки используется SHA-256, а не bcrypt. Уникальность `key_hash` обеспечивается индексом.

### webhooks — Подписки на вебхуки

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | uuid (PK) | нет | `gen_random_uuid()` | Идентификатор подписки |
| `user_id` | uuid (FK → users.id) | нет | — | Владелец |
| `url` | text | нет | — | Нормализованный адрес приёмника |
| `events` | text[] | нет | — | Список видов событий |
| `is_active` | boolean | нет | `true` | Активность подписки |
| `last_status_code` | integer | да | — | HTTP-код последней попытки доставки |
| `last_attempt_at` | timestamptz | да | — | Время последней попытки |
| `created_at` | timestamptz | нет | `now()` | Время создания |

Уникальна пара `(user_id, url)`. Секрет подписи и токен верификации выводятся приложением из ключа сервера, пользователя и URL; отдельных колонок для них нет. Нормализацию URL и допустимые события проверяет приложение; CHECK для URL и элементов `events` в БД отсутствует.

`last_status_code` и `last_attempt_at` хранят последнюю попытку на самой подписке. Неактивная подписка не получает новые доставки и не выбирается воркером; уже накопленная очередь сохраняется с учётом вытеснения устаревших версий.

### webhook_deliveries — Очередь доставки вебхуков

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | uuid (PK) | нет | `gen_random_uuid()` | Идентификатор версии события (`delivery_id`), сохраняется при повторах этой версии |
| `webhook_id` | uuid (FK → webhooks.id) | нет | — | Подписка |
| `event` | text | нет | — | Вид события |
| `payload` | jsonb | нет | — | Разрешённый снимок сущности в JSON, отличающийся от REST-представления |
| `create_at` | timestamptz | нет | `clock_timestamp()` | Время регистрации версии события (именно `create_at`, не `created_at`) |
| `attempts` | integer | нет | `0` | Число попыток отправки |
| `next_attempt_at` | timestamptz | нет | `now()` | Срок следующей попытки или истечения аренды |
| `delivered_at` | timestamptz | да | — | Время успешной доставки |
| `failed_at` | timestamptz | да | — | Время окончательного отказа |
| `last_status_code` | integer | да | — | HTTP-код последней попытки |
| `entity_type` | text | нет | — | Тип сущности: `sms` или `device` |
| `entity_id` | uuid | нет | — | Идентификатор сущности; не внешний ключ |
| `lease_token` | uuid | да | — | Токен аренды, защищающий от результата устаревшего воркера |

Группа определяется тройкой `(webhook_id, entity_type, entity_id)`; отдельных таблиц групп или пакетов нет. CHECK `webhook_entity_type_check` допускает только `sms` и `device`. `entity_id` намеренно не имеет FOREIGN KEY: событие удаления должно пережить исходную сущность.

Ожидающая версия события уникальна по `(webhook_id, event, entity_id)`, когда `delivered_at`, `failed_at` и `lease_token` равны NULL. Повторное событие вытесняет ожидающую версию и получает новый `id`; активно отправляемая версия не изменяется. Поэтому идентификатор стабилен для повторов одной версии, но не для всех обновлений сущности.

Функции БД `enqueue_webhook_event`, `normalize_webhook_group`, `claim_webhook_packet` и `finish_webhook_group` согласуют очередь через транзакционные advisory-блокировки. Внутри группы порядок задают `create_at`, приоритет вида события и `id`. Захват увеличивает `attempts`, выдаёт `lease_token` и аренду на минуту; результат принимается только с подходящим токеном. После пяти неуспешных попыток доставка становится окончательно неуспешной. Размер пакета передаётся в функцию; фиксированного потолка 20 после миграции `000048` нет.

### dispatch_tasks — Задачи распределения SMS

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | uuid (PK) | нет | `gen_random_uuid()` | Идентификатор задачи |
| `user_id` | uuid (FK → users.id) | нет | — | Аккаунт, которому нужен проход распределения |
| `status` | text | нет | `'queued'::text` | Состояние: `queued`, `running`, `failed` |
| `attempts` | integer | нет | `0` | Номер попытки |
| `next_attempt_at` | timestamptz | нет | `now()` | Не раньше какого момента можно взять задачу |
| `lease_until` | timestamptz | да | — | Срок аренды выполняющейся задачи |
| `last_error` | text | да | — | Ошибка последней попытки |
| `created_at` | timestamptz | нет | `now()` | Время создания |
| `failed_at` | timestamptz | да | — | Время неудачной попытки |
| `traceparent` | text | да | — | Контекст трассировки W3C; обновляется новым триггером распределения |

Задача означает проход по очереди аккаунта, а не отправку одной SMS. Успешная задача удаляется; неудачная попытка оставляет строку `failed`. CHECK ограничивает состояния, частичный UNIQUE разрешает не более одной строки `queued` на аккаунт; соседство `queued` и `running` допустимо.

Транзакционное состояние задачи хранится в БД. Уведомления будят воркеры, но не заменяют перечитывание состояния и не являются источником истины. Проход распределения выполняет воркер. Подробности — [sms-dispatch-design.md](sms-dispatch-design.md).

### balancer_round_robin — Состояние циклической балансировки

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `user_id` | uuid (PK, FK → users.id) | нет | — | Аккаунт |
| `last_device_id` | uuid (FK → devices.id) | да | — | Последнее устройство, фактически получившее SMS |
| `updated_at` | timestamptz | нет | `now()` | Время обновления состояния |

Одна необязательная строка на аккаунт для стратегии `round_robin`. Удаление последнего устройства обнуляет закладку, удаление пользователя удаляет состояние.

### balancer_native_weight — Состояние взвешенной циклической балансировки

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `user_id` | uuid (PK, FK → users.id) | нет | — | Аккаунт |
| `last_device_id` | uuid (FK → devices.id) | да | — | Последнее устройство, фактически получившее SMS |
| `current_count` | integer | нет | `0` | Количество последовательных выдач текущему устройству |
| `updated_at` | timestamptz | нет | `now()` | Время обновления состояния |

Одна необязательная строка на аккаунт для `weighted_round_robin`. Счётчик сохраняет положение внутри серии выдач одному устройству между проходами. CHECK для неотрицательности `current_count` в схеме нет.

### balancer_smooth_weight — Состояние плавной взвешенной балансировки

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `device_id` | uuid (PK, FK → devices.id) | нет | — | Устройство |
| `current_weight` | integer | нет | `0` | Текущий накопленный вес |
| `updated_at` | timestamptz | нет | `now()` | Время обновления состояния |

Одна необязательная строка на устройство для `smooth_weighted_round_robin`; владелец определяется через `devices`. Удаление устройства удаляет состояние. У `random` и `least_loaded` отдельных таблиц состояния нет.

### instances — Экземпляры сервера

| Поле | Тип и ключи | NULL | По умолчанию | Назначение |
|---|---|---|---|---|
| `id` | text (PK) | нет | — | Идентификатор экземпляра backend |
| `last_seen_at` | timestamptz | нет | `now()` | Время последнего heartbeat экземпляра |

Каждый экземпляр backend обновляет heartbeat раз в 15 секунд. Cron считает экземпляр устаревшим после 45 секунд и раз в минуту удаляет его запись и снимает онлайн с его устройств. Прямых внешних ключей у таблицы нет.

### Служебные объекты

`schema_migrations` обслуживает golang-migrate: `version bigint` — PK и номер миграции, `dirty boolean NOT NULL` — признак незавершённого применения. Обе колонки обязательны, DEFAULT отсутствует. Таблица не является предметной сущностью и не включена в диаграммы ниже.

Расширение `pg_cron` хранит свои задания и историю в схеме `cron`; `pg_stat_statements` предоставляет статистические представления. Они также не входят в предметную модель.

## Внешние ключи и удаление

Все FK направлены к PK соответствующей таблицы. Если не указано иное, удаление пользователя каскадно удаляет его OTP-сессии, пользовательские сессии, сессии привязки, устройства, сессии устройств, настройки, SMS, API-ключи, вебхуки, задачи и состояние балансировщиков аккаунта. Это физическое удаление отличается от отвязки устройства (`devices.user_id = NULL`).

| Дочерняя таблица и поля | Родитель | ON DELETE |
|---|---|---|
| `api_keys.user_id` | `users.id` | `CASCADE` |
| `balancer_native_weight.last_device_id` | `devices.id` | `SET NULL` |
| `balancer_native_weight.user_id` | `users.id` | `CASCADE` |
| `balancer_round_robin.last_device_id` | `devices.id` | `SET NULL` |
| `balancer_round_robin.user_id` | `users.id` | `CASCADE` |
| `balancer_smooth_weight.device_id` | `devices.id` | `CASCADE` |
| `device_binding_sessions.bound_device_id` | `devices.id` | `CASCADE` |
| `device_binding_sessions.user_id` | `users.id` | `CASCADE` |
| `device_sessions.device_id` | `devices.id` | `CASCADE` |
| `device_sessions.user_id` | `users.id` | `CASCADE` |
| `device_settings.default_sim_id` | `sims.id` | `SET NULL` |
| `device_settings.device_id` | `devices.id` | `CASCADE` |
| `device_settings.user_id` | `users.id` | `CASCADE` |
| `devices.user_id` | `users.id` | `CASCADE` |
| `dispatch_tasks.user_id` | `users.id` | `CASCADE` |
| `otp_sessions.user_id` | `users.id` | `CASCADE` |
| `sessions.user_id` | `users.id` | `CASCADE` |
| `sims.device_id` | `devices.id` | `SET NULL` |
| `sms.assigned_device_id` | `devices.id` | `SET NULL` |
| `sms.device_took_id` | `devices.id` | `SET NULL` |
| `sms.requested_device_id` | `devices.id` | `SET NULL` |
| `sms.requested_sim_id` | `sims.id` | `SET NULL` |
| `sms.sim_took_id` | `sims.id` | `SET NULL` |
| `sms.status` | `sms_statuses.name` | `NO ACTION` |
| `sms.user_id` | `users.id` | `CASCADE` |
| `user_device_defaults.user_id` | `users.id` | `CASCADE` |
| `webhook_deliveries.webhook_id` | `webhooks.id` | `CASCADE` |
| `webhooks.user_id` | `users.id` | `CASCADE` |

`NO ACTION` у `sms.status` запрещает удаление используемого статуса. Все ссылки из SMS на устройства/SIM допускают NULL и используют `SET NULL`, поэтому физическое удаление этих сущностей сохраняет само сообщение. При удалении устройства его сессии, настройки и плавные веса удаляются каскадом; ссылки на него в сессиях привязки также удаляют эти сессии. Настройки/SMS могут иметь дополнительные проверки владения в сервисах — внешние ключи сами по себе равенство аккаунтов не обеспечивают.

## Триггеры и функции БД

### Уведомления панели

Миграции `000040`–`000042` создают построчные AFTER-триггеры. Через `emit_user_event` они вызывают `pg_notify('user_event', ...)` с полями `kind`, `user_id` и необязательным `data`. Уведомление доставляется после коммита транзакции; для NULL-пользователя событие не создаётся.

| Триггер | Таблица и операция | Вид события |
|---|---|---|
| `sms_user_event` | `sms`: INSERT/UPDATE/DELETE | `sms` |
| `devices_user_event` | `devices`: INSERT/UPDATE/DELETE | `device` |
| `device_settings_user_event` | `device_settings`: INSERT/UPDATE/DELETE | `device` |
| `user_device_defaults_user_event` | `user_device_defaults`: INSERT/UPDATE/DELETE | `device` |
| `sims_user_event` | `sims`: INSERT/UPDATE/DELETE | `device` |
| `api_keys_user_event` | `api_keys`: INSERT/UPDATE/DELETE | `api_key` |
| `webhooks_user_event` | `webhooks`: INSERT/UPDATE/DELETE | `webhook` |
| `device_binding_sessions_bound` | `device_binding_sessions`: UPDATE `bound_device_id`, NULL → не NULL | `bound:<session_id>` |
| `users_unbind_strategy_event` | `users`: изменение `unbind_pending_sms_strategy` | `device` |

Общая функция `notify_user_event` при смене `user_id` уведомляет старого и нового владельцев. `notify_sim_user_event` определяет владельца через устройство: при DELETE берёт `OLD.device_id`, иначе `NEW.device_id`. Она не рассылает отдельное событие старому устройству при переносе SIM. Событие привязки несёт `data` с JSON-строкой `{ "deviceId": "…" }`. Отдельных триггеров панели на `balancer_strategy` и `hold_degrade_to_reassign` нет.

### Время статуса SMS и очередь вебхуков

`ensure_sms_status_at` — BEFORE INSERT/UPDATE на `sms`, подставляющий `NOW()` вместо отсутствующего `status_at` (миграция `000050`). Он не вычисляет переходы статусов, `processing_at` или `sent_at`: это делают SQL-запросы приложения.

Функции очереди вебхуков (миграции `000045`–`000048`):

| Функция | Назначение |
|---|---|
| `webhook_event_priority` | Приоритет создания/приёма, обновления и удаления при одинаковом времени |
| `webhook_group_key` | Ключ транзакционной advisory-блокировки группы |
| `normalize_webhook_group` | Нормализация истёкших аренд, вытесненных версий и исчерпанных попыток |
| `enqueue_webhook_event` | Постановка/замена ожидающей версии и вытеснение устаревших событий |
| `claim_webhook_packet` | Захват готового пакета одной подписки с арендой |
| `finish_webhook_group` | Применение результата группы с проверкой токена аренды |

Вебхуки ставятся в очередь адаптером приложения в транзакции через функцию БД; AFTER-триггеры уведомлений панели не создают доставки вебхуков.

## Фоновое обслуживание

Задания регистрирует `InitPgCron` из [postgres/db.go](../backend/internal/infra/outbound/postgres/db.go) при запуске сервера после применения миграций.

| Задание | Расписание | Действие |
|---|---|---|
| `cleanup-expired-sessions` | `0 0 * * *` | Удаляет `sessions` с `expires_at < NOW()` |
| `reap-dead-instance-devices` | `* * * * *` | Обнуляет поля соединения и снимает онлайн у устройств, чей инстанс не обновлялся более 45 секунд |
| `reap-dead-instances` | `* * * * *` | Удаляет инстансы с `last_seen_at < NOW() - 45 seconds` |
| `cleanup-webhook-deliveries` | `0 * * * *` | Предназначено для удаления завершённых доставок старше 7 дней; см. расхождение ниже |
| `cleanup-binding-sessions` | `* * * * *` | Удаляет истёкшие непривязанные сессии и привязанные спустя час после `expires_at` |
| `cleanup-dispatch-task-failures` | `0 * * * *` | Удаляет `failed`-задачи с `failed_at` старше 7 дней; `queued` и `running` не затрагивает |

**Известное расхождение кода со схемой:** SQL задания `cleanup-webhook-deliveries` в `InitPgCron` всё ещё фильтрует по `occurred_at`, хотя миграция `000045` переименовала колонку в `create_at`. На актуальной схеме такой запрос завершается ошибкой; автоматическую очистку вебхуков нельзя считать работающей до исправления кода. В этой актуализации изменена только документация.

Отдельного cron-задания очистки `otp_sessions` в текущем `InitPgCron` нет. Истечение срока учитывает сервис авторизации; нельзя приравнивать отказ в использовании истёкшей строки к её автоматическому удалению.

## ER-диаграмма с атрибутами

Показаны все 19 таблиц приложения, все их поля и 28 внешних ключей. `||` — ровно один, `o|` — ноль или один, `o{` — ноль или много. Сплошная линия означает, что FK входит в PK дочерней таблицы, пунктирная — что не входит. Составные и частичные уникальные ограничения описаны в тексте и разделе индексов.

```mermaid
erDiagram
    users {
        uuid id PK
        varchar(255) email UK
        timestamp created_at
        text unbind_pending_sms_strategy
        text balancer_strategy
        boolean hold_degrade_to_reassign
    }

    otp_sessions {
        uuid id PK
        uuid user_id FK
        varchar(255) code_hash
        timestamp expires_at
        timestamp created_at
        integer attempts
    }

    sessions {
        uuid id PK
        uuid user_id FK
        varchar(64) token_hash UK
        timestamp expires_at
        timestamp created_at
    }

    device_binding_sessions {
        uuid id PK
        uuid user_id FK
        timestamp expires_at
        timestamp created_at
        uuid bound_device_id FK
    }

    devices {
        uuid id PK
        uuid user_id FK
        integer battery
        boolean is_charging
        boolean is_online
        timestamp last_online_at
        timestamp created_at
        varchar(8) short_id UK
        varchar(32) agent_version
        varchar(32) android_version
        text android_id
        uuid online_conn_id
        text online_instance_id
    }

    device_sessions {
        uuid id PK
        uuid device_id FK
        uuid user_id FK
        varchar(64) token_hash UK
        timestamp created_at
    }

    device_settings {
        uuid device_id PK, FK
        uuid user_id PK, FK
        varchar(255) name
        boolean is_active
        uuid default_sim_id FK
        integer queue_capacity
        integer balancer_weight
        timestamp created_at
    }

    user_device_defaults {
        uuid user_id PK, FK
        boolean is_active
        integer queue_capacity
        integer balancer_weight
    }

    sims {
        uuid id PK
        uuid device_id FK
        integer slot
        text operator
        integer carrier_id
        text phone_number
    }

    sms {
        uuid id PK
        uuid user_id FK
        text message
        varchar(20) correspondent_phone_number
        sms_direction direction
        uuid requested_device_id FK
        uuid device_took_id FK
        timestamp created_at
        timestamp updated_at
        varchar(50) status FK
        uuid requested_sim_id FK
        uuid sim_took_id FK
        text error_message
        uuid assigned_device_id FK
        timestamptz assigned_at
        timestamptz handed_at
        timestamptz processing_at
        timestamptz sent_at
        timestamptz status_at
    }

    sms_statuses {
        varchar(50) name PK
    }

    api_keys {
        uuid id PK
        uuid user_id FK
        varchar(255) name
        varchar(64) key_hash UK
        boolean is_active
        timestamp created_at
        timestamptz last_used_at
    }

    webhooks {
        uuid id PK
        uuid user_id FK
        text url
        text_array events
        boolean is_active
        integer last_status_code
        timestamptz last_attempt_at
        timestamptz created_at
    }

    webhook_deliveries {
        uuid id PK
        uuid webhook_id FK
        text event
        jsonb payload
        timestamptz create_at
        integer attempts
        timestamptz next_attempt_at
        timestamptz delivered_at
        timestamptz failed_at
        integer last_status_code
        text entity_type
        uuid entity_id
        uuid lease_token
    }

    dispatch_tasks {
        uuid id PK
        uuid user_id FK
        text status
        integer attempts
        timestamptz next_attempt_at
        timestamptz lease_until
        text last_error
        timestamptz created_at
        timestamptz failed_at
        text traceparent
    }

    balancer_round_robin {
        uuid user_id PK, FK
        uuid last_device_id FK
        timestamptz updated_at
    }

    balancer_native_weight {
        uuid user_id PK, FK
        uuid last_device_id FK
        integer current_count
        timestamptz updated_at
    }

    balancer_smooth_weight {
        uuid device_id PK, FK
        integer current_weight
        timestamptz updated_at
    }

    instances {
        text id PK
        timestamptz last_seen_at
    }

    users ||..o{ api_keys : "user_id"
    devices o|..o{ balancer_native_weight : "last_device_id"
    users ||--o| balancer_native_weight : "user_id"
    devices o|..o{ balancer_round_robin : "last_device_id"
    users ||--o| balancer_round_robin : "user_id"
    devices ||--o| balancer_smooth_weight : "device_id"
    devices o|..o{ device_binding_sessions : "bound_device_id"
    users ||..o{ device_binding_sessions : "user_id"
    devices ||..o{ device_sessions : "device_id"
    users ||..o{ device_sessions : "user_id"
    sims o|..o{ device_settings : "default_sim_id"
    devices ||--o{ device_settings : "device_id"
    users ||--o{ device_settings : "user_id"
    users o|..o{ devices : "user_id"
    users ||..o{ dispatch_tasks : "user_id"
    users ||..o{ otp_sessions : "user_id"
    users ||..o{ sessions : "user_id"
    devices o|..o{ sims : "device_id"
    devices o|..o{ sms : "assigned_device_id"
    devices o|..o{ sms : "device_took_id"
    devices o|..o{ sms : "requested_device_id"
    sims o|..o{ sms : "requested_sim_id"
    sims o|..o{ sms : "sim_took_id"
    sms_statuses ||..o{ sms : "status"
    users ||..o{ sms : "user_id"
    users ||--o| user_device_defaults : "user_id"
    webhooks ||..o{ webhook_deliveries : "webhook_id"
    users ||..o{ webhooks : "user_id"
```

## Упрощённая ER-диаграмма без атрибутов

Для отчёта: показаны все 19 таблиц и 28 внешних ключей без атрибутов. Обозначения кратности и обязательности сохранены: `||` — ровно один, `o|` — ноль или один, `o{` — ноль или много. Подписи линий обозначают роли внешних ключей; несколько FK между одной парой таблиц показаны отдельно. Сплошные и пунктирные линии имеют тот же смысл, что и в полной ER-диаграмме.

```mermaid
erDiagram
    users ||..o{ api_keys : "user_id"
    devices o|..o{ balancer_native_weight : "last_device_id"
    users ||--o| balancer_native_weight : "user_id"
    devices o|..o{ balancer_round_robin : "last_device_id"
    users ||--o| balancer_round_robin : "user_id"
    devices ||--o| balancer_smooth_weight : "device_id"
    devices o|..o{ device_binding_sessions : "bound_device_id"
    users ||..o{ device_binding_sessions : "user_id"
    devices ||..o{ device_sessions : "device_id"
    users ||..o{ device_sessions : "user_id"
    sims o|..o{ device_settings : "default_sim_id"
    devices ||--o{ device_settings : "device_id"
    users ||--o{ device_settings : "user_id"
    users o|..o{ devices : "user_id"
    users ||..o{ dispatch_tasks : "user_id"
    users ||..o{ otp_sessions : "user_id"
    users ||..o{ sessions : "user_id"
    devices o|..o{ sims : "device_id"
    devices o|..o{ sms : "assigned_device_id"
    devices o|..o{ sms : "device_took_id"
    devices o|..o{ sms : "requested_device_id"
    sims o|..o{ sms : "requested_sim_id"
    sims o|..o{ sms : "sim_took_id"
    sms_statuses ||..o{ sms : "status"
    users ||..o{ sms : "user_id"
    users ||--o| user_device_defaults : "user_id"
    webhooks ||..o{ webhook_deliveries : "webhook_id"
    users ||..o{ webhooks : "user_id"
    instances
```

`instances` показана отдельно: логическая ссылка из `devices.online_instance_id` не подкреплена FK. Прямой связи `users → sims` нет; владелец SIM определяется через устройство. Служебная `schema_migrations` в диаграммы не включена.

## Индексы

Все перечисленные индексы — B-tree. Ниже перечислены дополнительные индексы, объявленные через CREATE INDEX; индексы PK и UNIQUE-ограничений в эту таблицу не дублируются. UNIQUE-ограничения помимо PK: `users(email)`, `devices(short_id)`, `device_sessions(device_id, user_id)`.

| Индекс | Таблица | Ключи, INCLUDE и условие |
|---|---|---|
| `idx_api_keys_key_hash` (UNIQUE) | `api_keys` | `(key_hash)` |
| `idx_api_keys_user_id` | `api_keys` | `(user_id)` |
| `idx_device_binding_sessions_expires_at` | `device_binding_sessions` | `(expires_at)` |
| `idx_device_binding_sessions_user_id` | `device_binding_sessions` | `(user_id)` |
| `idx_device_sessions_token_hash` (UNIQUE) | `device_sessions` | `(token_hash)` |
| `idx_devices_android_id` (UNIQUE) | `devices` | `(android_id) WHERE ((android_id IS NOT NULL) AND (android_id <> '9774d56d682e549c'::text))` |
| `idx_devices_user_id` | `devices` | `(user_id)` |
| `idx_dispatch_tasks_queued_due` | `dispatch_tasks` | `(next_attempt_at) WHERE (status = 'queued'::text)` |
| `idx_dispatch_tasks_queued_user` (UNIQUE) | `dispatch_tasks` | `(user_id) WHERE (status = 'queued'::text)` |
| `idx_dispatch_tasks_running_user` | `dispatch_tasks` | `(user_id) WHERE (status = 'running'::text)` |
| `idx_otp_sessions_user_id` | `otp_sessions` | `(user_id, expires_at)` |
| `idx_sessions_expires_at` | `sessions` | `(expires_at)` |
| `idx_sessions_token_hash` (UNIQUE) | `sessions` | `(token_hash)` |
| `idx_sims_device_id` | `sims` | `(device_id)` |
| `idx_sims_device_id_slot` (UNIQUE) | `sims` | `(device_id, slot) WHERE (phone_number IS NULL)` |
| `idx_sims_phone_number` (UNIQUE) | `sims` | `(phone_number) WHERE (phone_number IS NOT NULL)` |
| `idx_sms_assigned_device_id_status` | `sms` | `(assigned_device_id, status) WHERE (assigned_device_id IS NOT NULL)` |
| `idx_sms_backlog` | `sms` | `(requested_device_id) WHERE ((assigned_device_id IS NULL) AND ((status)::text = 'pending'::text))` |
| `idx_sms_incoming_user_created` | `sms` | `(user_id, created_at) WHERE (direction = 'incoming'::sms_direction)` |
| `idx_sms_out_user_created` | `sms` | `(user_id, created_at) WHERE (direction = 'outgoing'::sms_direction)` |
| `idx_sms_out_user_processing` | `sms` | `(user_id, processing_at) WHERE ((direction = 'outgoing'::sms_direction) AND (processing_at IS NOT NULL))` |
| `idx_sms_out_user_sent` | `sms` | `(user_id, sent_at) WHERE ((direction = 'outgoing'::sms_direction) AND (sent_at IS NOT NULL))` |
| `idx_sms_out_user_status` | `sms` | `(user_id, status) WHERE (direction = 'outgoing'::sms_direction)` |
| `idx_sms_out_user_updated` | `sms` | `(user_id, updated_at) INCLUDE (status) WHERE (direction = 'outgoing'::sms_direction)` |
| `idx_sms_outgoing_counters` | `sms` | `(user_id) INCLUDE (status, created_at, processing_at, sent_at, updated_at) WHERE (direction = 'outgoing'::sms_direction)` |
| `idx_sms_pending_queue` | `sms` | `(user_id, created_at, id) WHERE ((direction = 'outgoing'::sms_direction) AND ((status)::text = 'pending'::text))` |
| `idx_sms_user_id_created_at` | `sms` | `(user_id, created_at DESC)` |
| `idx_sms_user_status_at` | `sms` | `(user_id, status_at DESC NULLS LAST, id)` |
| `idx_webhook_deliveries_pending` | `webhook_deliveries` | `(next_attempt_at) WHERE ((delivered_at IS NULL) AND (failed_at IS NULL))` |
| `idx_webhooks_user_id` | `webhooks` | `(user_id)` |
| `idx_webhooks_user_url` (UNIQUE) | `webhooks` | `(user_id, url)` |
| `webhook_deliveries_group_order` | `webhook_deliveries` | `(webhook_id, entity_type, entity_id, create_at, webhook_event_priority(event), id) INCLUDE (next_attempt_at, lease_token, attempts, event) WHERE ((delivered_at IS NULL) AND (failed_at IS NULL))` |
| `webhook_deliveries_waiting_unique` (UNIQUE) | `webhook_deliveries` | `(webhook_id, event, entity_id) WHERE ((delivered_at IS NULL) AND (failed_at IS NULL) AND (lease_token IS NULL))` |

Частичные индексы SIM обеспечивают глобальную уникальность известного номера и уникальность позиции без номера. Они не запрещают NULL в `device_id`/`slot` и не вводят общую уникальность слота для всех SIM.

Индексы `idx_sms_out_user_*` обслуживают раздельные счётчики исходящих SMS по текущим статусам и временам входа в этапы; старый покрывающий `idx_sms_outgoing_counters` также остаётся в схеме. Индекс `idx_sms_status_device_id` исчез при удалении старой колонки `status` в миграции `000006`. После миграций `000021`–`000022` вместо единственного `device_id` используются раздельные запрошенное и назначенное устройства.

`webhook_deliveries_waiting_unique` ограничивает только ожидающие версии без активной аренды. `webhook_deliveries_group_order` ускоряет поиск головы и порядок событий группы; `idx_webhook_deliveries_pending` — поиск готовых попыток. Частичный `idx_dispatch_tasks_queued_user` ограничивает число ожидающих задач, но не запрещает историю `failed` и параллельное существование `running`.

## Изменение схемы

Сервер запускает golang-migrate из `/migrations` при старте; локально сервер следует запускать через Docker. Новая миграция добавляется парой `NNNNNN_name.up.sql` / `.down.sql`. После изменения схемы или SQL-запросов нужно выполнить `sqlc generate` из `backend/`; каталог `sqlcdb` вручную не редактируется.

При изменении дерева статусов синхронно обновляются SQL в `queries/sms.sql` и правила `internal/entity/sms_status.go`; при изменении данных для вебхуков — снимки `webhook_enqueuer.go`. Для новых сущностей панели нужны соответствующие триггеры уведомлений. Описание алгоритма распределения и его незавершённых планов находится в [sms-dispatch-design.md](sms-dispatch-design.md); планы не являются описанием уже применённой схемы.
