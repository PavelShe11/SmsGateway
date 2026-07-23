# Карта сценариев отправки SMS

> Актуализировано по коду после переноса диспетчеризации из Hub в `SmsService`
> (см. коммит `refactor(backend): move SMS status-update logic into service layer`).
> Вся бизнес-логика выбора и назначения SMS живёт в `internal/service/sms.go`.
> `internal/infra/inbound/ws/hub.go` — чистый транспорт: держит WS-соединения,
> умеет только `SendSmsTask`/`SendConfig`/`SendDeviceState`/`ConnectedDevicesForUser`,
> сам ничего не решает.

## 1. Жизненный цикл SMS

Переходы `sent → delivered / delivery_error` — асинхронные: Android SmsManager вызывает callback при ответе оператора. Дерево переходов задано в `entity/sms_status.go` (`smsLifecycleTree`, `CanTransition`) — переход разрешён на любого потомка в дереве, не только на прямого; переходы назад/в сторону запрещены.

```mermaid
stateDiagram-v2
    [*] --> pending : POST /sms/send\n(пользователь / REST API)

    pending --> canceled : пользователь отменяет\nPATCH /sms/{id}\nstatus=canceled\n[только из pending]

    pending --> processing : ClaimForDevice\n(атомарный UPDATE\nстатус pending→processing)

    processing --> sent : устройство передало\nоператору\nPATCH /sms/{id}\nstatus=sent

    processing --> send_error : SmsManager вернул ошибку\nPATCH /sms/{id}\nstatus=send_error

    sent --> delivered : callback от оператора\nPATCH /sms/{id}\nstatus=delivered

    sent --> delivery_error : callback от оператора\nPATCH /sms/{id}\nstatus=delivery_error

    canceled --> [*]
    delivered --> [*]
    send_error --> [*]
    delivery_error --> [*]
```

Важно: переход `pending → processing` устройство отдельным PATCH-запросом **не подтверждает** — он делается сервером синхронно, атомарным `UPDATE` (`ClaimSmsForDevice`), в момент, когда сервер решает отправить `task:send_sms`. Первое, что реально приходит от устройства — это `sent`/`send_error`.

---

## 2. Маршрутизация SMS по устройствам

Диспетчеризация — не push-модель «Hub решает», а **event-driven**: каждое из нескольких точечных событий в бэкенде вызывает `SmsService.DispatchNextSmsForUser(userID)` или `SmsService.DispatchNextSmsForDevice(device)`, которые пытаются протолкнуть ровно одну SMS дальше. Очередь как таковая нигде не «крутится» — нет ни воркера, ни тикера, ни pg_cron job для неё.

```mermaid
flowchart TD
    T[Триггер: см. §3] --> C[SmsService.DispatchNextSmsForUser]
    C --> D{hub.ConnectedDevicesForUser\nвсе WS-подключения этого юзера,\nвключая is_active=false}
    D -- пусто --> E[SMS остаётся pending\nдо следующего триггера]
    D -- есть --> F[Для каждого устройства:\nDispatchNextSmsForDevice]

    F --> I["FindPendingForDevice (SQL)"]
    I --> J{Есть строка?}
    J -- Нет --> K["Ничего не отправлять\n(is_active=false и другие условия\nотфильтрованы прямо в SQL)"]
    J -- Да --> L["ClaimForDevice (атомарный UPDATE\nWHERE status='pending')"]
    L --> M{claimed = true?}
    M -- Нет --> N[Проиграли гонку другому\nустройству/вызову — выходим]
    M -- Да --> O[hub.SendSmsTask\nWS task:send_sms]
    O --> P{Ошибка отправки\nв сокет?}
    P -- Да --> Q[Откат: UpdateStatus → pending]
    P -- Нет --> R[Готово, ждём PATCH от устройства]
```

**Критерии подбора SMS для устройства** — все проверяются одним SQL-запросом `FindPendingSmsForDevice` (`infra/outbound/postgres/queries/sms.sql:82-99`), не в Go-коде:

| Условие | Описание |
| --- | --- |
| `direction = 'outgoing' AND status = 'pending'` | Только исходящие, ещё не взятые в работу |
| `EXISTS(... d.is_active = true)` | Устройство должно быть активно — проверка идёт по БД, а не по полю переданной в функцию Go-структуры `*entity.Device` |
| `device_id IS NULL AND sim_id IS NULL` | SMS без привязки — подходит любому устройству |
| `device_id = this_device` | SMS явно привязана к конкретному устройству |
| `sim_id IS NOT NULL AND sim.device_id = this_device` | SMS привязана к SIM-карте этого устройства |
| `ORDER BY created_at ASC LIMIT 1` | Строго FIFO, по одной штуке за вызов |

Важное следствие: `hub.ConnectedDevicesForUser` отдаёт **все** WS-подключения пользователя, не фильтруя по `is_active` — неактивное, но подключённое устройство исправно попадёт в перебор `DispatchNextSmsForDevice`, но `FindPendingForDevice` для него всегда вернёт пусто.

---

## 3. Триггеры диспетчеризации

Список исчерпывающий — других мест, откуда вызывается `DispatchNextSmsForUser`/`DispatchNextSmsForDevice`, в кодовой базе нет (проверено `grep` по `internal/`).

| # | Триггер | Файл:строка | Вызывает | Смысл |
| --- | --- | --- | --- | --- |
| 1 | Создана новая SMS | `service/sms.go:95` (`Send`) | `DispatchNextSmsForUser` | Сразу попробовать раздать свежую SMS по всем онлайн-устройствам юзера |
| 2 | Устройство отчиталось о статусе | `service/sms.go:212` (`UpdateDeviceTook`) | `DispatchNextSmsForDevice` (то же устройство) | После **любого** статуса от устройства (`sent`, `send_error`, `delivered`, `delivery_error`) — попробовать отдать этому устройству следующую задачу |
| 3 | Устройство подключилось по WS | `infra/inbound/ws/handler.go:117` (`ServeWS`) | `DispatchNextSmsForDevice` (это устройство) | «При появлении устройства онлайн сервер сразу отправляет pending SMS» — только для только что подключившегося устройства, не для всех устройств юзера |
| 4 | Устройство удалено | `infra/inbound/http/handler/devices.go:289` (`DeleteDevice`) | `DispatchNextSmsForUser` | После `ResetProcessingForDevice` (см. §7) освобождённые SMS раздаются оставшимся устройствам юзера |

### Не-триггеры (осознанные пробелы)

- **`EditDevice` (`is_active: false → true`)** — `infra/inbound/http/handler/devices.go:234-256` — НЕ вызывает диспетчеризацию. Устройство, которое включили обратно, не получит накопившиеся pending SMS автоматически — только когда сработает один из триггеров выше (новая SMS, статус от другого устройства и т.д.). На практике часто «скрыто» тем, что `SendDeviceState` при желании реактивирует устройство и оно само переподключается — но если WS-сессия не рвалась, разрыва не будет.
- **Периодических/cron-триггеров нет.** `postgres.InitPgCron` (см. CLAUDE.md) используется только для очистки OTP-кодов, к очереди SMS отношения не имеет.

---

## 4. Атомарность выбора устройства

`ClaimSmsForDevice` (`queries/sms.sql:101-104`) — это `UPDATE sms SET status='processing', device_took_id=$1 WHERE id=$2 AND status='pending'` c `:execrows`. Если несколько устройств одновременно проходят `DispatchNextSmsForDevice` и обоим `FindPendingForDevice` вернул одну и ту же неадресованную SMS (`device_id IS NULL`), выиграет только один `UPDATE` — второй получит `0` affected rows, `ClaimForDevice` вернёт `claimed=false`, и `DispatchNextSmsForDevice` тихо завершится без ошибки (`service/sms.go:126-129`). Гонка разрешается на уровне БД, не в Go.

---

## 5. Сценарий 1 — Устройство онлайн, всё ок

```mermaid
sequenceDiagram
    actor User
    participant API as HTTP API
    participant Svc as SmsService + DB
    participant Hub as WS Hub (транспорт)
    participant Device as Android Device

    User->>API: POST /sms/send
    API->>Svc: SmsService.Send()
    Svc->>Svc: INSERT sms (status=pending)
    Svc->>Svc: DispatchNextSmsForUser(userID)
    Svc->>Hub: hub.ConnectedDevicesForUser(userID)
    Hub-->>Svc: [device]
    Svc->>Svc: FindPendingForDevice → sms
    Svc->>Svc: ClaimForDevice → processing
    Svc->>Hub: hub.SendSmsTask(deviceID, sms)
    Hub->>Device: WS task:send_sms {sms_id, message, phone_number, to_sim}
    API-->>User: 200 {id}

    Device->>Device: SmsManager.sendTextMessage()

    Device->>API: PATCH /sms/{id} {status: sent, sim_slot}
    Note over API: deviceToken auth
    API->>Svc: UpdateDeviceTook(sent, sim_took_id)
    Svc->>Svc: DispatchNextSmsForDevice(device)
    Note over Svc: FindPendingForDevice вернёт nil,<br/>т.к. других pending для устройства нет

    Note over Device: Async: callback от оператора
    Device->>API: PATCH /sms/{id} {status: delivered}
    API->>Svc: UpdateDeviceTook(delivered)
    Svc->>Svc: DispatchNextSmsForDevice(device)
```

---

## 6. Сценарий 2 — Устройство офлайн

```mermaid
sequenceDiagram
    actor User
    participant API as HTTP API
    participant Svc as SmsService + DB
    participant Hub as WS Hub
    participant Device as Android Device

    User->>API: POST /sms/send
    API->>Svc: SmsService.Send()
    Svc->>Svc: INSERT sms (status=pending)
    Svc->>Svc: DispatchNextSmsForUser(userID)
    Svc->>Hub: hub.ConnectedDevicesForUser(userID)
    Hub-->>Svc: [] (пусто)
    Note over Svc: SMS остаётся pending
    API-->>User: 200 {id}

    Note over Device: ... устройство появляется онлайн ...

    Device->>API: GET /ws (WS handshake, X-Device-Token)
    API->>Svc: DeviceService.FindByToken(token)
    Svc-->>API: device
    API->>Svc: DeviceService.SetOnline(true)
    API->>Hub: hub.Register(deviceID, conn, device)
    API->>Hub: hub.SendConfig / hub.SendDeviceState
    API->>Svc: DispatchNextSmsForDevice(device) ← сразу после Register
    Svc->>Svc: FindPendingForDevice → sms
    Svc->>Svc: ClaimForDevice → processing
    Svc->>Hub: hub.SendSmsTask
    Hub->>Device: WS task:send_sms
```

---

## 7. Сценарий 3 — Устройство неактивно (IsActive = false)

Устройство онлайн (WS-соединение открыто), но отключено пользователем в настройках. Фильтрация происходит **в SQL**, не как отдельная проверка `if !device.IsActive` в коде диспетчеризации — Go-код такой ветки не содержит.

```mermaid
sequenceDiagram
    actor User
    participant API as HTTP API
    participant Svc as SmsService + DB
    participant Hub as WS Hub

    User->>API: POST /sms/send
    API->>Svc: SmsService.Send()
    Svc->>Svc: INSERT sms (status=pending)
    Svc->>Svc: DispatchNextSmsForUser(userID)
    Svc->>Hub: hub.ConnectedDevicesForUser(userID)
    Hub-->>Svc: [device] (устройство подключено, is_active никак не влияет на этот список)
    Svc->>Svc: FindPendingForDevice(userID, deviceID)
    Note over Svc: SQL: EXISTS(... d.is_active = true) = false → 0 строк
    Svc-->>Svc: nil, ничего не отправлять
    API-->>User: 200 {id}

    Note over User: SMS остаётся pending.<br/>Автоматической отправки не будет,<br/>пока не сработает один из триггеров §3<br/>(и устройство к тому моменту уже активно).
```

---

## 8. Сценарий 4 — Ошибка отправки (send_error)

```mermaid
sequenceDiagram
    participant Svc as SmsService + DB
    participant Hub as WS Hub
    participant Device as Android Device
    participant API as HTTP API

    Svc->>Hub: hub.SendSmsTask
    Hub->>Device: WS task:send_sms {sms_id, ...}

    Device->>Device: SmsManager → ошибка

    Device->>API: PATCH /sms/{id} {status: send_error, error: "..."}
    API->>Svc: UpdateDeviceTook(send_error, error_message)
    Svc->>Svc: DispatchNextSmsForDevice(device)
    Note over Svc: Ищет следующий pending SMS для устройства.<br/>Если есть — ClaimForDevice + SendSmsTask.
```

---

## 9. Сценарий 5 — Последовательная очередь (несколько SMS на устройство)

Сервер отправляет задачи строго по одной — следующая только после статуса предыдущей (`sent`/`send_error`, не обязательно `delivered`).

```mermaid
sequenceDiagram
    actor User
    participant API as HTTP API
    participant Svc as SmsService + DB
    participant Hub as WS Hub
    participant Device as Android Device

    User->>API: POST /sms/send (SMS #1)
    API->>Svc: INSERT sms #1 (pending) + Dispatch
    Svc->>Hub: SendSmsTask(#1)
    Hub->>Device: WS task:send_sms {sms_id: #1}

    User->>API: POST /sms/send (SMS #2)
    API->>Svc: INSERT sms #2 (pending) + Dispatch
    Note over Svc: FindPendingForDevice вернёт sms #2,<br/>но #1 уже в processing —<br/>ClaimForDevice для #2 всё равно сработает,<br/>т.к. ёмкость очереди сейчас не проверяется<br/>(см. отдельный план по queue_capacity)

    Note over Device: Устройство обрабатывает #1...
    Device->>API: PATCH /sms/#1 {status: sent}
    API->>Svc: UpdateDeviceTook(sent) → DispatchNextSmsForDevice
    Svc->>Svc: FindPendingForDevice → sms #2 (если ещё не забран)
```

> Обратите внимание: в текущей реализации `DispatchNextSmsForDevice` не проверяет, есть ли у устройства уже что-то в `processing` — она просто берёт следующий `pending` и клеймит его. Строгая последовательность «одна задача за раз» на практике держится за счёт того, что оба триггера (создание SMS и статус от устройства) почти всегда обрабатываются до того, как появится следующая SMS, а не за счёт явной блокировки. Это ровно та щель, которую должна закрыть будущая ёмкость очереди.

---

## 10. Сценарий 6 — Отмена пользователем

Доступна только для SMS в статусе `pending` (задача ещё не ушла на устройство).

```mermaid
sequenceDiagram
    actor User
    participant API as HTTP API
    participant Svc as SmsService + DB

    User->>API: PATCH /sms/{id} {status: canceled}
    Note over API: sessionAuth или apiKeyAuth
    API->>Svc: SmsService.UpdateStatus(canceled)
    Svc->>Svc: FindByID → CanTransition(current, canceled)?
    alt status = pending
        Svc->>Svc: UPDATE status = canceled
        API-->>User: 204
    else status ≠ pending
        Svc-->>API: ErrInvalidSmsStatus
        API-->>User: 409 Conflict
    end
```

---

## 11. Сценарий 7 — Устройство удалено, пока SMS в processing

```mermaid
sequenceDiagram
    actor User
    participant API as HTTP API
    participant Svc as DeviceService/SmsService
    participant Hub as WS Hub

    User->>API: DELETE /devices/{id}
    API->>Svc: DeviceService.DeleteDevice(id, userID)
    Svc->>Svc: ResetProcessingForDevice(id)
    Note over Svc: UPDATE sms SET status='pending',<br/>device_took_id=NULL, sim_took_id=NULL<br/>WHERE status='processing' AND device_took_id=id
    Svc->>Svc: DeleteDevice (сама запись устройства)
    Svc-->>API: ok
    API->>Hub: hub.Unregister(id)
    API->>Svc: DispatchNextSmsForUser(userID)
    Note over Svc: Освободившиеся SMS пытаются раздать<br/>другим устройствам юзера
    API-->>User: 204
```

Это единственное место в коде, где `processing`-SMS принудительно возвращается в `pending`.

---

## 12. Сценарий 8 — Устройство рвёт соединение, пока SMS в processing (известный пробел)

```mermaid
sequenceDiagram
    participant Device as Android Device
    participant Hub as WS Hub
    participant API as HTTP API
    participant Svc as SmsService + DB

    Note over Device: SMS #1 в processing,<br/>task:send_sms уже отправлен
    Device--xHub: WS-соединение обрывается<br/>(сеть, убили приложение, и т.п.)
    Hub->>API: defer: hub.Unregister(id)
    Hub->>API: defer: SetOnline(id, false)
    Note over API,Svc: ResetProcessingForDevice НЕ вызывается —<br/>это делает только DeleteDevice (см. §11).<br/>SMS #1 остаётся в processing навсегда,<br/>пока устройство само не пришлёт<br/>PATCH /sms/#1 при следующем подключении.
```

Восстановление в норме происходит на стороне мобильного приложения (см. §13): если устройство успело локально получить результат от `SmsManager` до обрыва, статус персистится в локальной очереди и досылается при переподключении. Если обрыв произошёл до того, как устройство вообще успело получить/обработать `task:send_sms`, SMS зависает в `processing` без какого-либо автоматического восстановления на сервере.

---

## 13. Устойчивость на стороне устройства (mobile-kmp)

Параллельно с серверной логикой mobile-kmp держит собственный локальный outbox — `data/SmsQueue.kt`, файл на диске с `outgoing`/`incoming`/`activity`.

- **`SmsRepository.updateSmsStatus()`** (`data/SmsRepository.kt:18-36`) — при любом статусе (включая `sent` из `SmsSender` и `delivered`/`delivery_error` из `SmsBroadcast`) сначала пишет в локальную очередь (`queue.upsertOutgoing`), и только потом пытается `PATCH /sms/{id}` через `apiClient.updateSmsStatus`. Успех — запись удаляется из локальной очереди; неудача (нет сети) — запись остаётся на диске.
- Локальный guard по рангу статуса (`status.rank <= current.status.rank → return`) не даёt откатить или задублировать более поздний статус — зеркалит серверный `CanTransition`, но проверяется раньше, на устройстве.
- **`SmsRepository.syncAll()`** (`data/SmsRepository.kt:45-55`) — досылает всё, что осталось в локальной очереди (`outgoing` и `incoming`). Вызывается из `GatewayStore` при `GatewayAction.ConnectionEstablished` (`store/GatewayStore.kt:169`), то есть при каждом успешном (пере)подключении по WS.

Из этого следует важное уточнение к §12: если устройство успело выполнить `SmsManager.sendTextMessage()` до обрыва связи, статус `sent`/`send_error` не теряется — он лежит на диске и досылается при реконнекте. Зависание в `processing` навсегда возможно только если обрыв произошёл **до** того, как устройство успело обработать `task:send_sms` (сообщение не дошло, либо процесс убит до вызова `SmsSender.send`).

---

## 14. Известные ограничения текущего механизма

- Ёмкость очереди устройства нигде не проверяется — `ClaimForDevice` заберёт SMS независимо от того, сколько у устройства уже в `processing`/`sent` (см. §9). Планируется отдельной фичей `queue_capacity`.
- `sms_delay` хранится в БД и показывается в панели, но нигде не применяется как пауза между отправками — ни в `DispatchNextSmsForDevice`, ни в mobile-kmp (`SmsSender.send()` — fire-and-forget, `scope.launch` без задержки).
- Реактивация устройства (`is_active: false → true`) не запускает диспетчеризацию — см. §3.
- Обрыв WS-соединения без удаления устройства не освобождает зависшие `processing`-SMS на сервере — см. §12.
