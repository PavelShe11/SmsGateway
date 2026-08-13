# Проектирование базы данных

**Дата:** 12.03.2026
**СУБД:** PostgreSQL
**SQL-тулинг:** sqlc

---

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

### device_binding_codes — Коды привязки устройств

| Поле         | Тип                  | Описание           |
|--------------|----------------------|--------------------|
| `id`         | uuid (PK)            | Идентификатор      |
| `user_id`    | uuid (FK → users)    | Пользователь       |
| `code`       | varchar (unique)     | Код привязки       |
| `expires_at` | timestamp            | Время истечения    |
| `used_at`    | timestamp (nullable) | Дата использования |
| `created_at` | timestamp            | Дата создания      |

---

### devices — Устройства

| Поле             | Тип               | Описание                                                                 |
|------------------|-------------------|--------------------------------------------------------------------------|
| `id`             | uuid (PK)         | Идентификатор                                                            |
| `user_id`        | uuid (FK → users) | Владелец                                                                 |
| `token_hash`     | varchar           | Хеш device_token (bcrypt)                                                |
| `name`           | varchar           | Модель устройства                                                        |
| `is_active`      | boolean           | Включена ли отправка SMS                                                 |
| `default_sim_id` | uuid (FK → sims)  | SIM по умолчанию для отправки без явного выбора; `NULL` — авто (слот выбирает ОС) |
| `battery`        | integer           | Уровень заряда (%)                                                       |
| `is_charging`    | boolean           | Статус зарядки                                                           |
| `is_online`      | boolean           | Статус подключения                                                       |
| `last_online_at` | timestamp         | Последний отклик                                                         |
| `created_at`     | timestamp         | Дата подключения                                                         |

> Список SIM устройства не хранится на `devices` — он живёт в таблице `sims` (единственный источник истины) и отдаётся панели живым подзапросом при чтении устройства.
>
> `default_sim_id` ссылается на конкретную строку `sims` (identity — номер телефона), а не на физический slot: slot нестабилен — перестановка SIM-лотка меняет, какая карта сейчас в слоте N, и числовая настройка молча указывала бы на другую карту. `ON DELETE SET NULL` — если выбранная SIM удаляется из `sims`, настройка тихо откатывается в "авто".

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
| `device_id`      | uuid (FK → devices, null)   | Назначенное устройство: либо явно запрошено отправителем, либо проставлено клеймом при диспетчеризации (§8 `sms-dispatch-design.md`). `NULL` — ещё никому не назначена |
| `device_took_id` | uuid (FK → devices, null)   | Устройство, фактически взявшее SMS в работу — проставляется первым отчётом устройства (`processing`)                                                  |
| `sim_id`         | uuid (FK → sims, null)      | Запрошенная SIM-карта при отправке. Если указана — отправка через конкретную SIM (и соответствующее устройство). Если не указана — SIM по умолчанию. |
| `sim_took_id`    | uuid (FK → sims, null)      | SIM-карта, фактически выполнившая операцию (отправку или получение SMS)                                                                              |
| `created_at`     | timestamp                   | Дата создания                                                                                                                                        |
| `updated_at`     | timestamp                   | Дата последнего обновления статуса                                                                                                                   |

**Enum SmsStatus:**

| Значение         | Описание                             |
|------------------|--------------------------------------|
| `pending`        | Ожидание обработки                   |
| `processing`     | Обрабатывается                       |
| `sent`           | Отправлено на устройство             |
| `send_error`     | Ошибка произошедшая на устройстве    |
| `delivered`      | Отправка sms на обработку провайдеру |
| `delivery_error` | Ошибка произошедшая у провайдера     |
| `canceled`       | Отмена отправки sms                  |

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

    device_binding_codes {
        uuid id PK
        uuid user_id FK
        varchar code UK
        timestamp expires_at
        timestamp used_at
        timestamp created_at
    }

    devices {
        uuid id PK
        uuid user_id FK
        varchar token_hash
        varchar name
        boolean is_active
        uuid default_sim_id FK
        integer battery
        boolean is_charging
        boolean is_online
        timestamp last_online_at
        timestamp created_at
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
        uuid device_id FK
        uuid device_took_id FK
        uuid sim_id FK
        uuid sim_took_id FK
        timestamp created_at
        timestamp updated_at
    }

    api_keys {
        uuid id PK
        uuid user_id FK
        varchar name
        varchar key_hash
        boolean is_active
        timestamp created_at
    }

    users ||--o{ otp_codes : ""
    users ||--o{ sessions : ""
    users ||--o{ device_binding_codes : ""
    users ||--o{ devices : ""
    users ||--o{ sms : ""
    users ||--o{ api_keys : ""
    devices ||--o{ sims : ""
    sims ||--o| devices : "default_sim_id"
    devices ||--o{ sms : "device_id"
    devices ||--o{ sms : "device_took_id"
    sims ||--o{ sms : "sim_id"
    sims ||--o{ sms : "sim_took_id"
```

---

## Индексы

| Таблица                | Поле                    | Причина                                           |
|------------------------|-------------------------|---------------------------------------------------|
| `otp_codes`            | `user_id`, `expires_at` | Поиск актуального кода пользователя               |
| `sessions`             | `token_hash`            | Аутентификация по session token                   |
| `sessions`             | `expires_at`            | Cron-очистка истёкших сессий                      |
| `device_binding_codes` | `code`                  | Поиск при привязке устройства                     |
| `devices`              | `token_hash`            | Аутентификация устройства при WebSocket handshake |
| `devices`              | `user_id`               | Список устройств пользователя                     |
| `sims`                 | `device_id`             | Список SIM-карт устройства                        |
| `sms`                  | `user_id`, `created_at` | Список SMS с сортировкой                          |
| `sms`                  | `status`, `device_id`   | Выборка pending SMS для очереди                   |
| `api_keys`             | `key_hash`              | Аутентификация по API-ключу                       |
