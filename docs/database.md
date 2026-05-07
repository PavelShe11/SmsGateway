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
| `to_sim`         | integer           | Дефолтный слот SIM: `-2` дефолтная, `-1` случайная, `0+` конкретный слот |
| `sms_delay`      | integer           | Задержка между исходящими SMS (секунды, по умолчанию 0)                  |
| `battery`        | integer           | Уровень заряда (%)                                                       |
| `is_charging`    | boolean           | Статус зарядки                                                           |
| `is_online`      | boolean           | Статус подключения                                                       |
| `last_online_at` | timestamp         | Последний отклик                                                         |
| `sim_list`       | jsonb             | Список SIM: `[{ slot, operator }]`                                       |
| `created_at`     | timestamp         | Дата подключения                                                         |

---

### sims — SIM-карты устройств

| Поле        | Тип                     | Описание                              |
|-------------|-------------------------|---------------------------------------|
| `id`        | uuid (PK)               | Идентификатор SIM-карты               |
| `device_id` | uuid (FK → devices)     | Устройство, в котором установлена SIM |
| `slot`      | integer                 | Номер слота SIM-карты (0-based)       |
| `operator`  | text                    | Название оператора                    |
|             | UNIQUE(device_id, slot) |                                       |

Таблица заполняется автоматически при каждом heartbeat от устройства (upsert).
SIM-карты идентифицируются по UUID, что позволяет при отправке SMS точно адресовать конкретную SIM.

---

### sms — SMS сообщения

| Поле             | Тип                         | Описание                                                                                                                                             |
|------------------|-----------------------------|------------------------------------------------------------------------------------------------------------------------------------------------------|
| `id`             | uuid (PK)                   | Идентификатор                                                                                                                                        |
| `user_id`        | uuid (FK → users)           | Владелец                                                                                                                                             |
| `message`        | text                        | Текст сообщения                                                                                                                                      |
| `phone_number`   | varchar                     | Номер телефона                                                                                                                                       |
| `direction`      | enum                        | Направление: `outgoing` / `incoming`                                                                                                                 |
| `status`         | varchar (FK → sms_statuses) | Статус (см. ниже)                                                                                                                                    |
| `device_id`      | uuid (FK → devices, null)   | Запрошенное устройство. Устройство, через которое отправитель хотел отправить SMS. Если не указано — любое доступное.                                |
| `device_took_id` | uuid (FK → devices, null)   | Устройство, фактически обработавшее SMS                                                                                                              |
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
        integer to_sim
        integer sms_delay
        integer battery
        boolean is_charging
        boolean is_online
        timestamp last_online_at
        jsonb sim_list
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
        varchar phone_number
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
