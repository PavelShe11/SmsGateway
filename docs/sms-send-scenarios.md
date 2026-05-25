# Карта сценариев отправки SMS

## 1. Жизненный цикл SMS

Переходы `sent → delivered / delivery_error` — асинхронные: Android SmsManager вызывает callback при ответе оператора.

```mermaid
stateDiagram-v2
    [*] --> pending : POST /api/sms/send\n(пользователь / REST API)

    pending --> canceled : пользователь отменяет\nPATCH /sms/{id}\nstatus=canceled\n[только из pending]

    pending --> processing : сервер отправляет\ntask:send_sms по WS\nи устройство подтверждает\nPATCH /sms/{id}\nstatus=processing

    processing --> sent : устройство передало\nоператору\nPATCH /sms/{id}\nstatus=sent

    processing --> send_error : SmsManager вернул ошибку\nPATCH /sms/{id}\nstatus=send_error

    sent --> delivered : callback от оператора\nPATCH /sms/{id}\nstatus=delivered

    sent --> delivery_error : callback от оператора\nPATCH /sms/{id}\nstatus=delivery_error

    canceled --> [*]
    delivered --> [*]
    send_error --> [*]
    delivery_error --> [*]
```

---

## 2. Маршрутизация SMS по устройствам

`Hub.SendNextSmsForUser()` перебирает все онлайн-устройства пользователя и для каждого вызывает `Hub.SendNextSms()`.
`FindPendingForDevice` выбирает первый подходящий SMS из очереди (сортировка по `created_at ASC`).

```mermaid
flowchart TD
    A[POST /api/sms/send] --> B[Создать SMS\nstatus=pending\nin DB]
    B --> C[Hub.SendNextSmsForUser]
    C --> D{Есть онлайн-устройства\nпользователя в Hub?}

    D -- Нет --> E[SMS остаётся pending\nдо следующего события]

    D -- Да --> F[Для каждого устройства\nvызвать SendNextSms]

    F --> G{device.IsActive?}
    G -- false --> H[Пропустить устройство]
    G -- true --> I[FindPendingForDevice\nin DB]

    I --> J{Есть подходящий\npending SMS?}
    J -- Нет --> K[Ничего не отправлять]
    J -- Да --> L[Отправить task:send_sms\nпо WebSocket]
```

**Критерии подбора SMS для устройства** (`FindPendingForDevice`):

| Условие на SMS | Описание |
| --- | --- |
| `device_id IS NULL AND sim_id IS NULL` | SMS без привязки — подходит любому устройству |
| `device_id = this_device` | SMS привязан к конкретному устройству |
| `sim_id IS NOT NULL AND sim.device_id = this_device` | SMS привязан к SIM-карте этого устройства |

---

## 3. Сценарий 1 — Устройство онлайн, всё ок

```mermaid
sequenceDiagram
    actor User
    participant API as HTTP API
    participant SvcDB as SmsService + DB
    participant Hub as WS Hub
    participant Device as Android Device

    User->>API: POST /api/sms/send
    API->>SvcDB: SmsService.Send()
    SvcDB->>SvcDB: INSERT sms (status=pending)
    SvcDB->>Hub: pusher.SendNextSmsForUser(userID)
    Hub->>SvcDB: FindPendingForDevice(userID, deviceID)
    SvcDB-->>Hub: sms (pending)
    Hub->>Device: WS task:send_sms {sms_id, message, phone_number, to_sim}
    API-->>User: 200 {id}

    Device->>API: PATCH /sms/{id} {status: processing}
    Note over API: deviceToken auth
    API->>SvcDB: UpdateDeviceTook(processing, device_id, sim_took_id)
    API->>Hub: Hub.SendNextSms(device) — ищет следующий
    Note over Hub: FindPendingForDevice вернёт nil,<br/>т.к. у устройства нет других pending

    Device->>Device: SmsManager.sendTextMessage()

    Device->>API: PATCH /sms/{id} {status: sent, sim_slot}
    API->>SvcDB: UpdateDeviceTook(sent, sim_took_id)
    API->>Hub: Hub.SendNextSms(device)

    Note over Device: Async: callback от оператора
    Device->>API: PATCH /sms/{id} {status: delivered}
    API->>SvcDB: UpdateDeviceTook(delivered)
    API->>Hub: Hub.SendNextSms(device)
```

---

## 4. Сценарий 2 — Устройство офлайн

SMS создаётся и ждёт в `pending`. Когда устройство подключается, сервер сразу отправляет очередь.

```mermaid
sequenceDiagram
    actor User
    participant API as HTTP API
    participant SvcDB as SmsService + DB
    participant Hub as WS Hub
    participant Device as Android Device

    User->>API: POST /api/sms/send
    API->>SvcDB: SmsService.Send()
    SvcDB->>SvcDB: INSERT sms (status=pending)
    SvcDB->>Hub: pusher.SendNextSmsForUser(userID)
    Note over Hub: Нет онлайн-устройств для этого пользователя
    Hub-->>SvcDB: (нет операций)
    API-->>User: 200 {id}

    Note over Device: ... устройство появляется онлайн ...

    Device->>API: GET /ws?token=... (WS handshake)
    API->>SvcDB: DeviceService.FindByToken(token)
    SvcDB-->>API: device
    API->>SvcDB: DeviceService.SetOnline(true)
    API->>Hub: Hub.Register(deviceID, conn, device)
    API->>Hub: Hub.SendNextSms(device) ← сразу после Register
    Hub->>SvcDB: FindPendingForDevice(userID, deviceID)
    SvcDB-->>Hub: sms (pending)
    Hub->>Device: WS task:send_sms
```

---

## 5. Сценарий 3 — Устройство неактивно (IsActive = false)

Устройство онлайн, но отключено пользователем в настройках.

```mermaid
sequenceDiagram
    actor User
    participant API as HTTP API
    participant SvcDB as SmsService + DB
    participant Hub as WS Hub
    participant Device as Android Device

    User->>API: POST /api/sms/send
    API->>SvcDB: SmsService.Send()
    SvcDB->>SvcDB: INSERT sms (status=pending)
    SvcDB->>Hub: pusher.SendNextSmsForUser(userID)
    Hub->>Hub: SendNextSms(device)
    Note over Hub: device.IsActive = false → ранний выход
    Hub-->>SvcDB: (нет операций)
    API-->>User: 200 {id}

    Note over User,Device: SMS остаётся pending.<br/>Автоматической отправки не будет,<br/>пока пользователь не активирует устройство<br/>и не появится новый триггер (новый SMS или переподключение устройства).
```

---

## 6. Сценарий 4 — Ошибка отправки (send_error)

Устройство получило задачу, но Android SmsManager вернул ошибку.

```mermaid
sequenceDiagram
    participant Hub as WS Hub
    participant Device as Android Device
    participant API as HTTP API
    participant SvcDB as SmsService + DB

    Hub->>Device: WS task:send_sms {sms_id, ...}

    Device->>API: PATCH /sms/{id} {status: processing}
    API->>SvcDB: UpdateDeviceTook(processing)
    API->>Hub: Hub.SendNextSms(device) — нет следующего

    Device->>Device: SmsManager → ошибка

    Device->>API: PATCH /sms/{id} {status: send_error, error: "..."}
    API->>SvcDB: UpdateDeviceTook(send_error, error_message)
    API->>Hub: Hub.SendNextSms(device)
    Note over Hub: Ищет следующий pending SMS для устройства.<br/>Если есть — отправляет следующую задачу.
```

---

## 7. Сценарий 5 — Последовательная очередь (несколько SMS на устройство)

Сервер отправляет задачи строго по одной — следующая только после статуса предыдущей.

```mermaid
sequenceDiagram
    actor User
    participant API as HTTP API
    participant SvcDB as SmsService + DB
    participant Hub as WS Hub
    participant Device as Android Device

    User->>API: POST /api/sms/send (SMS #1)
    API->>SvcDB: INSERT sms #1 (pending)
    SvcDB->>Hub: SendNextSmsForUser
    Hub->>SvcDB: FindPendingForDevice → sms #1
    Hub->>Device: WS task:send_sms {sms_id: #1}

    User->>API: POST /api/sms/send (SMS #2)
    API->>SvcDB: INSERT sms #2 (pending)
    SvcDB->>Hub: SendNextSmsForUser
    Hub->>SvcDB: FindPendingForDevice
    Note over SvcDB: sms #1 уже в processing,<br/>sms #2 — следующий pending,<br/>но возвращается только один.<br/>Hub отправит sms #2 только если<br/>устройство свободно.
    Hub->>Device: WS task:send_sms {sms_id: #2}

    Note over Device: Устройство обрабатывает #1...
    Device->>API: PATCH /sms/#1 {status: sent}
    API->>SvcDB: UpdateDeviceTook(sent)
    API->>Hub: Hub.SendNextSms(device)
    Hub->>SvcDB: FindPendingForDevice → sms #2
    Hub->>Device: WS task:send_sms {sms_id: #2}
```

---

## 8. Сценарий 6 — Отмена пользователем

Доступна только для SMS в статусе `pending` (задача ещё не ушла на устройство).

```mermaid
sequenceDiagram
    actor User
    participant API as HTTP API
    participant SvcDB as SmsService + DB

    User->>API: PATCH /sms/{id} {status: canceled}
    Note over API: sessionAuth или apiKeyAuth
    API->>SvcDB: SmsService.UpdateStatus(canceled)
    SvcDB->>SvcDB: FindByID → проверить current status
    alt status = pending
        SvcDB->>SvcDB: UPDATE status = canceled
        API-->>User: 204
    else status ≠ pending
        SvcDB-->>API: ErrInvalidSmsStatus
        API-->>User: 409 Conflict
    end
```
