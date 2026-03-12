# Проектирование базы данных

**Дата:** 12.03.2026
**СУБД:** PostgreSQL
**SQL-тулинг:** sqlc

---

## Таблицы

### users — Пользователи

| Поле | Тип | Описание |
| --- | --- | --- |
| `id` | uuid (PK) | Идентификатор |
| `email` | varchar (unique) | Email пользователя |
| `created_at` | timestamp | Дата регистрации |

---

### otp_codes — OTP-коды авторизации

| Поле | Тип | Описание |
| --- | --- | --- |
| `id` | uuid (PK) | Идентификатор |
| `user_id` | uuid (FK → users) | Пользователь |
| `code_hash` | varchar | Хеш OTP-кода (bcrypt) |
| `expires_at` | timestamp | Время истечения (2 минуты) |
| `created_at` | timestamp | Дата создания |

---

### refresh_tokens — Refresh токены

| Поле | Тип | Описание |
| --- | --- | --- |
| `id` | uuid (PK) | Идентификатор (используется как `refresh_token_id` в payload access token) |
| `user_id` | uuid (FK → users) | Пользователь |
| `token_hash` | varchar | Хеш refresh токена (bcrypt) |
| `expires_at` | timestamp | Время истечения (30 дней) |
| `created_at` | timestamp | Дата создания |

---

### device_binding_codes — Коды привязки устройств

| Поле | Тип | Описание |
| --- | --- | --- |
| `id` | uuid (PK) | Идентификатор |
| `user_id` | uuid (FK → users) | Пользователь |
| `code` | varchar (unique) | Код привязки |
| `expires_at` | timestamp | Время истечения |
| `used_at` | timestamp (nullable) | Дата использования |
| `created_at` | timestamp | Дата создания |

---

### devices — Устройства

| Поле | Тип | Описание |
| --- | --- | --- |
| `id` | uuid (PK) | Идентификатор |
| `user_id` | uuid (FK → users) | Владелец |
| `token_hash` | varchar | Хеш device_token (bcrypt) |
| `name` | varchar | Модель устройства |
| `is_active` | boolean | Включена ли отправка SMS |
| `to_sim` | integer | Дефолтный слот SIM: `-2` дефолтная, `-1` случайная, `0+` конкретный слот |
| `sms_delay` | integer | Задержка между исходящими SMS (секунды, по умолчанию 0) |
| `battery` | integer | Уровень заряда (%) |
| `is_charging` | boolean | Статус зарядки |
| `is_online` | boolean | Статус подключения |
| `last_online_at` | timestamp | Последний отклик |
| `sim_list` | jsonb | Список SIM: `[{ slot, operator }]` |
| `created_at` | timestamp | Дата подключения |

---

### sms — SMS сообщения

| Поле | Тип | Описание |
| --- | --- | --- |
| `id` | uuid (PK) | Идентификатор |
| `user_id` | uuid (FK → users) | Владелец |
| `message` | text | Текст сообщения |
| `phone_number` | varchar | Номер телефона |
| `direction` | enum | Направление: `outgoing` / `incoming` |
| `status` | enum | Статус (см. ниже) |
| `device_id` | uuid (FK → devices, nullable) | Запрошенное устройство-отправитель |
| `device_took_id` | uuid (FK → devices, nullable) | Устройство, фактически обработавшее SMS |
| `to_sim` | integer (nullable) | Слот SIM для отправки |
| `created_at` | timestamp | Дата создания |
| `updated_at` | timestamp | Дата последнего обновления статуса |

**Enum SmsStatus:**

| Значение | Применимость |
| --- | --- |
| `pending` | исходящие, входящие |
| `processing` | исходящие, входящие |
| `sent` | исходящие |
| `send_error` | исходящие |
| `delivered` | исходящие, входящие |
| `delivery_error` | исходящие |

---

### api_keys — API ключи

| Поле | Тип | Описание |
| --- | --- | --- |
| `id` | uuid (PK) | Идентификатор |
| `user_id` | uuid (FK → users) | Владелец |
| `name` | varchar | Название ключа |
| `key_hash` | varchar | Хеш ключа (bcrypt) |
| `is_active` | boolean | Статус ключа |
| `created_at` | timestamp | Дата создания |

---

## Связи

```
users ──< otp_codes
users ──< refresh_tokens
users ──< device_binding_codes
users ──< devices
users ──< sms
users ──< api_keys
devices ──< sms (device_id)
devices ──< sms (device_took_id)
```

---

## Индексы

| Таблица | Поле | Причина |
| --- | --- | --- |
| `otp_codes` | `user_id`, `expires_at` | Поиск актуального кода пользователя |
| `refresh_tokens` | `id`, `expires_at` | Поиск при logout и cron-очистке |
| `device_binding_codes` | `code` | Поиск при привязке устройства |
| `devices` | `token_hash` | Аутентификация устройства при WebSocket handshake |
| `devices` | `user_id` | Список устройств пользователя |
| `sms` | `user_id`, `created_at` | Список SMS с сортировкой |
| `sms` | `status`, `device_id` | Выборка pending SMS для очереди |
| `api_keys` | `key_hash` | Аутентификация по API-ключу |
