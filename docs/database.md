# Проектирование базы данных

**Дата:** 12.03.2026
**СУБД:** PostgreSQL
**SQL-тулинг:** sqlc

---

## Версия схемы

Миграция `000001_initial` создаёт полную схему на пустой базе. Для тестовых стендов со старой историей миграций (1–52) используйте новую базу. Следующая миграция получит номер `000002`.

## Таблицы

### users — Пользователи

| Поле         | Тип              | Описание           |
|--------------|------------------|--------------------|
| `id`         | uuid (PK)        | Идентификатор      |
| `email`      | varchar (unique) | Email пользователя |
| `created_at` | timestamp        | Дата регистрации   |

---

### otp_codes — OTP-коды авторизации

| Поле         | Тип               | Описание                   |
|--------------|-------------------|----------------------------|
| `id`         | uuid (PK)         | Идентификатор              |
| `user_id`    | uuid (FK → users) | Пользователь               |
| `code_hash`  | varchar           | Хеш OTP-кода (bcrypt)      |
| `expires_at` | timestamp         | Время истечения (2 минуты) |
| `created_at` | timestamp         | Дата создания              |

---

### sessions — Сессии пользователей

| Поле         | Тип               | Описание                                                      |
|--------------|-------------------|---------------------------------------------------------------|
| `id`         | uuid (PK)         | Идентификатор                                                 |
| `user_id`    | uuid (FK → users) | Пользователь                                                  |
| `token_hash` | varchar           | Хеш session token (bcrypt)                                    |
| `expires_at` | timestamp         | Время истечения (sliding window, +30 дней при каждом запросе) |
| `created_at` | timestamp         | Дата создания                                                 |

---

### device_binding_sessions — Сессии привязки устройств

| Поле              | Тип                           | Описание                                                               |
|-------------------|-------------------------------|------------------------------------------------------------------------|
| `id`              | uuid (PK)                     | Идентификатор; он же `session_id` в ссылке подключения                 |
| `user_id`         | uuid (FK → users)             | Пользователь                                                           |
| `expires_at`      | timestamp                     | Время истечения (10 минут)                                             |
| `bound_device_id` | uuid (FK → devices, nullable) | Устройство, привязавшееся по сессии; NULL — сессия ещё не использована |
| `created_at`      | timestamp                     | Дата создания                                                          |

Привязанные строки хранятся час после `expires_at`, остальные удаляет pg_cron сразу по истечении.

--------------|----------------------|--------------------|
| `id`         | uuid (PK)            | Идентификатор      |
| `user_id`    | uuid (FK → users)    | Пользователь       |
| `code`       | varchar (unique)     | Код привязки       |
| `expires_at` | timestamp            | Время истечения    |
| `used_at`    | timestamp (nullable) | Дата использования |
| `created_at` | timestamp            | Дата создания      |

---

### devices — Устройства (железо)

| Поле                 | Тип                    | Описание                                                       |
|----------------------|------------------------|-----------------------------------------------------------------|
| `id`                 | uuid (PK)              | Идентификатор                                                   |
| `user_id`            | uuid (FK → users)      | Текущий владелец; `NULL` — устройство отвязано                  |
| `short_id`           | varchar                | Короткий человекочитаемый идентификатор                         |
| `android_id`         | varchar                | Identity железа; по нему устройство узнаётся при перепривязке   |
| `battery`            | integer                | Уровень заряда (%)                                               |
| `is_charging`        | boolean                | Статус зарядки                                                   |
| `status`             | text                   | Готовность: `syncing` (по умолчанию) / `ready`; отдельно от online/active |
| `is_online`          | boolean                | Статус подключения                                               |
| `online_conn_id`     | uuid                   | Идентичность текущего WS-соединения                              |
| `online_instance_id` | text (FK → instances)  | Инстанс backend'а, держащий сокет                                |
| `agent_version`      | varchar                | Версия мобильного агента                                         |
| `android_version`    | varchar                | Версия Android                                                   |
| `last_online_at`     | timestamp              | Последний отклик                                                 |
| `created_at`         | timestamp              | Дата создания записи                                             |

> `is_online` производен от `online_conn_id`: CHECK `devices_online_consistent` требует
> `is_online = (online_conn_id IS NOT NULL)`, поэтому «онлайн без соединения» в таблице
> невозможен. Ставит онлайн только подключение сокета, снимают — закрытие сокета и
> pg_cron-чистка устройств мёртвых инстансов. Heartbeat `is_online` не меняет.
>
> Новое подключение атомарно меняет online_conn_id и status на syncing. Триггер
> reset_device_readiness сбрасывает готовность при offline, смене conn_id или владельца;
> CHECK не допускает ready у offline. Только device:ready текущего владельца,
> conn_id и instance переводит устройство в ready, в одной сервисной транзакции
> с dispatch_tasks и webhook-снимком. syncing исключён из кандидатов и Claim.
> status публикуется REST/webhook, online_conn_id остаётся внутренним.
>
> Настроек на этой таблице нет: строка одна на физическое железо, она переживает отвязку
> и лишь меняет владельца — любая настройка-колонка здесь досталась бы следующему
> владельцу. Настройки живут в `device_settings`, ключом по паре (устройство, владелец).
>
> Список SIM устройства не хранится отдельной колонкой — он живёт в таблице `sims`
> (единственный источник истины) и отдаётся панели живым подзапросом при чтении устройства.

---

### device_settings — Настройки устройства для конкретного аккаунта

| Поле              | Тип                     | Описание                                            |
|-------------------|-------------------------|-------------------------------------------------------|
| `device_id`       | uuid (PK, FK → devices) | Устройство                                             |
| `user_id`         | uuid (PK, FK → users)   | Аккаунт, которому принадлежат эти настройки           |
| `name`            | varchar                 | Имя устройства в панели                               |
| `is_active`       | boolean                 | Включена ли отправка SMS                              |
| `default_sim_id`  | uuid (FK → sims)        | SIM по умолчанию; `NULL` — авто (слот выбирает ОС)    |
| `queue_capacity`  | integer                 | Ёмкость очереди, 1–200                                |
| `balancer_weight` | integer                 | Вес в балансировке, 1–100                             |
| `created_at`      | timestamp               | Когда пара была заведена                              |

> Первичный ключ — сама пара `(device_id, user_id)`. Строка переживает отвязку устройства
> и при возврате к тому же аккаунту восстанавливается как есть; привязка к новому аккаунту
> заводит отдельную строку из его `user_device_defaults`. Физическое удаление устройства
> или аккаунта уносит настройки каскадом.
>
> `default_sim_id` ссылается на конкретную строку `sims` (identity — номер телефона), а не
> на физический slot: перестановка SIM-лотка меняет, какая карта сейчас в слоте N, и
> числовая настройка молча указывала бы на другую карту. `ON DELETE SET NULL` — если
> выбранная SIM удаляется, настройка тихо откатывается в «авто».

---

### user_device_defaults — Слепок настроек для новых устройств

| Поле              | Тип                   | Описание                              |
|-------------------|-----------------------|----------------------------------------|
| `user_id`         | uuid (PK, FK → users) | Владелец слепка                       |
| `is_active`       | boolean               | Значение по умолчанию                 |
| `queue_capacity`  | integer               | Значение по умолчанию, 1–200          |
| `balancer_weight` | integer               | Значение по умолчанию, 1–100          |

> Строка необязательна: её отсутствие означает дефолты СУБД (`is_active = true`,
> `queue_capacity = 30`, `balancer_weight = 1`), и провижининг настроек это учитывает.
> `name` и `default_sim_id` в слепок не входят — первое приезжает из bind-запроса
> телефона, второе ссылается на конкретную SIM.

---

### sims — SIM-карты

SIM — самостоятельная сущность, а не атрибут слота устройства: физическая SIM-карта может
переезжать между устройствами и слотами, оставаясь той же записью (тем же `id`).

| Поле              | Тип                            | Описание                                                            |
|-------------------|---------------------------------|-----------------------------------------------------------------------|
| `id`              | uuid (PK)                       | Идентификатор SIM-карты (стабилен при переезде между устройствами)   |
| `user_id`         | uuid (FK → users)               | Владелец                                                              |
| `device_id`       | uuid (FK → devices, nullable)   | Устройство, в котором SIM установлена сейчас; `NULL` — не привязана ни к одному устройству |
| `slot`            | integer (nullable)              | Текущий слот SIM-карты (0-based); `NULL`, если `device_id IS NULL`   |
| `operator`        | text                             | Название оператора                                                    |
| `subscription_id` | bigint (nullable)               | Android subscription ID (локален для конкретного устройства, обновляется при каждом heartbeat) |
| `carrier_id`      | integer (nullable)              | Android carrier ID оператора                                          |
| `phone_number`    | text (nullable)                 | Номер телефона SIM-карты — identity-ключ (см. ниже)                   |
|                   | UNIQUE(user_id, phone_number) WHERE phone_number IS NOT NULL | Identity SIM в рамках одного аккаунта |
|                   | UNIQUE(device_id, slot) WHERE phone_number IS NULL | Fallback-identity для SIM без известного номера (по позиции) |

**Identity и переезд между устройствами.** Пока `phone_number` неизвестен (не удалось прочитать
на устройстве), SIM идентифицируется по своей текущей позиции `(device_id, slot)` — ровно как раньше.
Как только номер известен, identity SIM становится пара `(user_id, phone_number)`: heartbeat с этим
номером ищет существующую запись **в рамках того же аккаунта** и обновляет её позицию на месте
(`device_id`, `slot`), а не создаёт новую. При удалении устройства SIM не удаляется
(`ON DELETE SET NULL`), а становится непривязанной (`device_id = NULL`).

Уникальность намеренно scoped по `user_id`, а не глобальна по `phone_number`: единственный источник
информации о состоянии SIM — heartbeat от устройства, у сервера нет доверенного сигнала о том, что
номер "освободился" у прежнего владельца. Поэтому при передаче SIM/устройства другому пользователю
(перепродажа телефона, физическая передача SIM) под новым `user_id` просто заводится новая запись —
старая не удаляется и не блокирует привязку, а провисает как устаревшая, пока владелец не удалит её
сам. Глобальная уникальность по `phone_number` либо жёстко блокировала бы такую передачу, либо
потребовала бы автоматического переноса `user_id` по совпадению самостоятельно заявленного клиентом
значения — что открывает возможность угона чужой SIM-записи одним лишь heartbeat с совпадающим номером.

Таблица заполняется автоматически при каждом heartbeat от устройства (upsert).
SIM-карты идентифицируются по UUID, что позволяет при отправке SMS точно адресовать конкретную SIM
(`sim_id`), либо адресовать по номеру телефона (`from_phone_number` в `POST /sms/send`, резолвится в
`sim_id` на сервере).

---

### sms — SMS сообщения

| Поле             | Тип                         | Описание                                                                                                                                             |
|------------------|-----------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------|
| `id`             | uuid (PK)                   | Идентификатор                                                                                                                                        |
| `user_id`        | uuid (FK → users)           | Владелец                                                                                                                                             |
| `message`        | text                        | Текст сообщения                                                                                                                                      |
| `correspondent_phone_number` | varchar          | Номер телефона собеседника: получателя для `outgoing`, отправителя для `incoming`                                                                    |
| `direction`      | enum                        | Направление: `outgoing` / `incoming`                                                                                                                 |
| `status`         | varchar (FK → sms_statuses) | Статус (см. ниже)                                                                                                                                    |
| `requested_device_id` | uuid (FK → devices, null) | Запрошенное устройство; не означает назначения |
| `assigned_device_id` | uuid (FK → devices, null) | Назначенное устройство |
| `assigned_at` | timestamptz (null) | Время назначения |
| `handed_at` | timestamptz (null) | Историческая граница возможной передачи: COALESCE при резервировании, не сбрасывается при реконнекте или ошибке сокета |
| `delivery_conn_id` | uuid (null) | Внутреннее резервирование попытки передачи в конкретное соединение, не ACK устройства и не журнал |
| `device_took_id` | uuid (FK → devices, null)   | Устройство, фактически взявшее SMS в работу — проставляется первым отчётом устройства (`on_device`)                                                  |
| `requested_sim_id` | uuid (FK → sims, null)      | Запрошенная SIM-карта при отправке. Если указана — отправка через конкретную SIM (и соответствующее устройство). Если не указана — SIM по умолчанию. |
| `sim_took_id`    | uuid (FK → sims, null)      | SIM-карта, фактически выполнившая операцию (отправку или получение SMS)                                                                              |
| `created_at`     | timestamp                   | Дата создания                                                                                                                                        |
| `updated_at`     | timestamp                   | Дата последнего обновления записи в БД                                                                                                                   |
| `status_at`      | timestamptz (CHECK NOT NULL) | Время получения текущего статуса: устройство передаёт момент события; для pending/canceled сервер ставит своё время. Отчёты без метки получают серверное время через BEFORE-триггер; исторические записи заполняются сохранёнными временами как приближением. |
| `on_device_at`  | timestamptz (null)          | Когда SMS вошла в `on_device`; ставится и при переходе сразу в более поздний статус. Для счётчиков дашборда                                         |
| `sent_at`        | timestamptz (null)          | Когда SMS вошла в `sent`; ставится и при переходе сразу в `delivered` / `delivery_error`. Для счётчиков дашборда                                     |

Доставке подлежат назначенные `pending` с `delivery_conn_id IS DISTINCT FROM devices.online_conn_id`
при совпадающем владельце, `ready`, online и живом instance. Частичный индекс
`idx_sms_pending_delivery` покрывает `(assigned_device_id, delivery_conn_id) WHERE status = 'pending'`.
Идентификаторы соединений не публикуются в SMS REST/webhook.

**Enum SmsStatus:**

| Значение         | Описание                             |
|------------------|--------------------------------------|
| `pending`        | Ожидание обработки                   |
| `on_device`     | На устройстве                       |
| `sent`           | Передано с устройства оператору             |
| `send_error`     | Ошибка произошедшая на устройстве    |
| `delivered`      | Доставлено получателю |
| `delivery_error` | Ошибка произошедшая у провайдера     |
| `canceled`       | Отмена отправки sms                  |
| `received`       | Входящее SMS сохранено на сервере    |

---

### api_keys — API ключи

| Поле         | Тип               | Описание           |
|--------------|-------------------|--------------------|
| `id`         | uuid (PK)         | Идентификатор      |
| `user_id`    | uuid (FK → users) | Владелец           |
| `name`       | varchar           | Название ключа     |
| `key_hash`   | varchar           | Хеш ключа (bcrypt) |
| `is_active`  | boolean           | Статус ключа       |
| `created_at` | timestamp         | Дата создания      |

---

### webhooks — Подписки на события

| Поле               | Тип                              | Описание                                                                    |
|--------------------|-----------------------------------|------------------------------------------------------------------------------|
| `id`               | uuid (PK)                         | Идентификатор                                                                |
| `user_id`          | uuid (FK → users, ON DELETE CASCADE) | Владелец подписки                                                         |
| `url`              | text                              | HTTPS-адрес приёмника (нормализован: без фрагмента и userinfo)               |
| `events`           | text[]                            | Подписанные виды событий (`sms:created`, `device:deleted` и т.д.)             |
| `is_active`        | boolean, default `true`           | Пауза: `false` — новые доставки для подписки не ставятся в очередь          |
| `last_status_code` | integer (nullable)                | HTTP-код последней попытки доставки (успешной или нет)                      |
| `last_attempt_at`  | timestamptz (nullable)            | Время последней попытки доставки                                            |
| `created_at`       | timestamptz, default `NOW()`      | Дата создания подписки                                                      |

> `last_status_code`/`last_attempt_at` живут на самой строке подписки, а не выбираются из
> `webhook_deliveries`: панель показывает только последнюю попытку, отдельного лога доставок
> наружу нет, а сама очередь доставок чистится независимо.
>
> `UNIQUE(user_id, url)` — не только гигиена: токен верификации и секрет подписи выводятся
> детерминированно именно из пары (`user_id`, `url`); два вебхука на один URL получили бы
> одинаковые значения и перестали бы быть различимыми сущностями.

---

### webhook_deliveries — Очередь доставки вебхуков

| Поле | Тип | Описание |
|---|---|---|
| `id` | uuid (PK) | Стабильный `delivery_id` события, в том числе при повторной доставке |
| `webhook_id` | uuid (FK → webhooks, ON DELETE CASCADE) | Подписка |
| `entity_type`, `entity_id` | text, uuid | Тип (`sms` или `device`) и ID сущности для группировки |
| `event` | text | Тип события |
| `payload` | jsonb | Разрешённый снимок для вебхука, отличный от REST-представления |
| `create_at` | timestamptz | Время регистрации события |
| `lease_token` | uuid (nullable) | Токен аренды, защищает запись результата от устаревшего воркера |
| `attempts` | integer | Число попыток |
| `next_attempt_at` | timestamptz | Срок повтора или истечения аренды |
| `delivered_at`, `failed_at` | timestamptz (nullable) | Время успеха или окончательной ошибки |
| `last_status_code` | integer (nullable) | HTTP-код последней попытки |

Группы по `(webhook_id, entity_type, entity_id)` вычисляются из очереди; отдельных таблиц групп или пакетов нет. Короткая транзакционная advisory-блокировка координирует постановку, захват и результат. Частичные индексы ускоряют выборку и обеспечивают уникальность ожидающих обновлений. Новые доставки создаются только для активных подписок на событие; уже поставленные записи сохраняются при редактировании подписки с учётом вытеснения устаревших обновлений.

---

### dispatch_tasks — Задачи на проход распределения SMS

| Поле              | Тип                                   | Описание                                                                 |
|-------------------|---------------------------------------|--------------------------------------------------------------------------|
| `id`              | uuid (PK)                             | Идентификатор задачи                                                     |
| `user_id`         | uuid (FK → users, ON DELETE CASCADE)  | Аккаунт, по которому нужен проход                                        |
| `status`          | text, default `queued`                | `queued` — ждёт; `running` — выполняется; `failed` — попытка не удалась  |
| `attempts`        | integer, default `0`                  | Номер попытки; у строки `failed` — какая по счёту попытка упала          |
| `next_attempt_at` | timestamptz, default `NOW()`          | Не раньше какого момента задачу `queued` можно взять                     |
| `lease_until`     | timestamptz (nullable)                | До какого момента задача `running` считается занятой                     |
| `last_error`      | text (nullable)                       | Текст ошибки неуспешного прохода                                         |
| `created_at`      | timestamptz, default `NOW()`          | Когда задача поставлена                                                  |
| `failed_at`       | timestamptz (nullable)                | Когда попытка упала; по нему работает автоочистка                        |
| `traceparent`     | text (nullable)                       | Трейс триггера (W3C traceparent): проход ссылается на него в Tempo. Перезаписывается последним триггером |

> Задача означает «пройдись по аккаунту», а не «отправь эту SMS». Успешная задача удаляется,
> поэтому в покое в таблице лежит только журнал `failed`, который `pg_cron` чистит через 7 дней.
> На аккаунт — не больше одной строки `queued`; `queued` рядом с `running` допустима.
> Подробно — `docs/sms-dispatch-design.md` §7, «Исполнение: задачи и воркеры».

---

## Триггеры уведомлений панели

Изменения, видимые в панели, уходят в `pg_notify('user_event', ...)` триггерами БД (миграции `000040`, `000041`, `000042`).

| Таблица                                                      | Вид события          |
|--------------------------------------------------------------|----------------------|
| `sms`                                                        | `sms`                |
| `devices`, `sims`, `device_settings`, `user_device_defaults` | `device`             |
| `users` (смена `unbind_pending_sms_strategy`)                | `device`             |
| `api_keys`                                                   | `api_key`            |
| `webhooks`                                                   | `webhook`            |
| `device_binding_sessions` (`bound_device_id` NULL → не NULL) | `bound:<session_id>` |

---

## ER-диаграмма

```mermaid
erDiagram
    users {
        uuid id PK
        varchar email UK
        timestamp created_at
    }

    otp_codes {
        uuid id PK
        uuid user_id FK
        varchar code_hash
        timestamp expires_at
        timestamp created_at
    }

    sessions {
        uuid id PK
        uuid user_id FK
        varchar token_hash
        timestamp expires_at
        timestamp created_at
    }

    device_binding_sessions {
        uuid id PK
        uuid user_id FK
        timestamp expires_at
        uuid bound_device_id FK
        timestamp created_at
    }

    devices {
        uuid id PK
        uuid user_id FK
        varchar short_id
        varchar android_id
        integer battery
        boolean is_charging
        boolean is_online
        text status
        uuid online_conn_id
        text online_instance_id FK
        varchar agent_version
        varchar android_version
        timestamp last_online_at
        timestamp created_at
    }

    device_settings {
        uuid device_id PK, FK
        uuid user_id PK, FK
        varchar name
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
    }

    sms {
        uuid id PK
        uuid user_id FK
        text message
        varchar correspondent_phone_number
        enum direction
        varchar status
        uuid requested_device_id FK
        uuid assigned_device_id FK
        timestamp assigned_at
        timestamp handed_at
        uuid delivery_conn_id
        uuid device_took_id FK
        uuid requested_sim_id FK
        uuid sim_took_id FK
        timestamp created_at
        timestamp updated_at
        timestamptz status_at
        timestamptz on_device_at
        timestamptz sent_at
    }

    api_keys {
        uuid id PK
        uuid user_id FK
        varchar name
        varchar key_hash
        boolean is_active
        timestamp created_at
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
        text entity_type
        uuid entity_id
        timestamptz create_at
        uuid lease_token
        integer attempts
        timestamptz next_attempt_at
        timestamptz delivered_at
        timestamptz failed_at
        integer last_status_code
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

    users ||--o{ otp_codes : ""
    users ||--o{ sessions : ""
    users ||--o{ device_binding_sessions : ""
    devices ||--o| device_binding_sessions : "bound_device_id"
    users ||--o{ devices : ""
    users ||--o{ device_settings : ""
    users ||--o| user_device_defaults : ""
    users ||--o{ sms : ""
    users ||--o{ api_keys : ""
    users ||--o{ webhooks : ""
    users ||--o{ dispatch_tasks : ""
    devices ||--o{ sims : ""
    devices ||--o{ device_settings : ""
    sims ||--o| device_settings : "default_sim_id"
    devices ||--o{ sms : "device_id"
    devices ||--o{ sms : "device_took_id"
    sims ||--o{ sms : "sim_id"
    sims ||--o{ sms : "sim_took_id"
    webhooks ||--o{ webhook_deliveries : ""
```

---

## Индексы

| Таблица                | Поле                    | Причина                                           |
|------------------------|-------------------------|---------------------------------------------------|
| `otp_codes`            | `user_id`, `expires_at` | Поиск актуального кода пользователя               |
| `sessions`             | `token_hash`            | Аутентификация по session token                   |
| `sessions`             | `expires_at`            | Cron-очистка истёкших сессий                      |
| `device_binding_sessions` | `expires_at`         | Cron-очистка истёкших сессий привязки             |
| `devices`              | `token_hash`            | Аутентификация устройства при WebSocket handshake |
| `devices`              | `user_id`               | Список устройств пользователя                     |
| `sims`                 | `device_id`             | Список SIM-карт устройства                        |
| `sms`                  | `user_id`, `created_at` | Фильтрация SMS по времени создания                          |
| `sms`                  | `assigned_device_id`, `delivery_conn_id` (частичный, pending) | Выборка назначенных SMS для доставки                   |
| `sms`                  | `user_id`, `created_at` (частичный, `WHERE direction = 'incoming'`) | Счётчик входящих на дашборде |
| `sms`                  | `user_id` + `INCLUDE (status, created_at, on_device_at, sent_at, updated_at)` (покрывающий, частичный, `WHERE direction = 'outgoing'`) | Счётчики исходящих на дашборде (Index Only Scan) |
| `sms`                  | `requested_device_id` (частичный, `WHERE assigned_device_id IS NULL AND status = 'pending'`) | Бэклог устройства в списке устройств (`backlog`) |
| `api_keys`             | `key_hash`              | Аутентификация по API-ключу                       |
| `webhooks`             | `user_id`, `url` (UNIQUE) | Уникальность подписки и вывод токена/секрета из пары (аккаунт, URL) |
| `webhooks`             | `user_id`               | Список подписок аккаунта                          |
| `webhook_deliveries` | Частичные индексы готовности и групп, уникальность ожидающих обновлений | Выборка и объединение событий очереди |
| `dispatch_tasks`       | `user_id` (UNIQUE, частичный, `WHERE status = 'queued'`) | Не больше одной ожидающей задачи на аккаунт |
| `dispatch_tasks`       | `next_attempt_at` (частичный, `WHERE status = 'queued'`) | Выборка задач, которые пора забрать в работу |
| `dispatch_tasks`       | `user_id` (частичный, `WHERE status = 'running'`) | Проверка «у аккаунта уже идёт проход» при заборе |

Список SMS сортируется по `status_at` (`sort_desc=true` — новые события сверху), неизвестное время — в конце; при равенстве используется `id ASC`. Индекс `idx_sms_user_status_at`: `(user_id, status_at DESC NULLS LAST, id)`. Технические изменения выдачи и синхронизация не меняют время текущего статуса.
