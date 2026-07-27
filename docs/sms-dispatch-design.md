# SMS Dispatch Design

> Главный дизайн-документ механизма отправки SMS. Актуализировано по коду после
> переноса диспетчеризации из Hub в `SmsService`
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

## 2. Ёмкость очереди устройства

TODO. Конкурентное окно `queue_capacity`: сколько SMS может одновременно находиться в `processing`+`sent` у одного устройства (переопределение сегодняшнего нуля проверок — см. §13, §18). Настраивается из панели, применяется на устройстве в реальном времени. Открытые вопросы: дефолтное значение при миграции, единая метрика загрузки, используемая также балансировкой (§4) и известными ограничениями (§18). См. `docs/plans/2026-07-23-sms-mechanism-roadmap.md`.

**Изменение значения в реальном времени — не требует отдельной стратегии.** Новое значение сохраняется и отображается сразу, но действует только как порог для будущих проверок гейта (`capacity - active`), не как активное ограничение задним числом. Если понизить `capacity` ниже текущего `active` (например, было 20, стало 10 при 20 уже в работе) — уже клеймленные SMS не откатываются и не отменяются; устройство просто перестаёт получать новые задачи, пока `active` естественным образом (по мере отчётов `sent`/`delivered`/`send_error`) не опустится ниже нового порога. Это не отдельный процесс "асинхронного уменьшения" — гейт не хранит никакого состояния "сколько было зарезервировано под старое значение", он всегда сравнивает текущий `active` с текущим `capacity` заново на каждой проверке, поэтому новый порог начинает действовать сам, без специального кода на переход между значениями.

---

## 3. Батчинг SMS на устройство

Клейм нескольких `pending` SMS за один проход диспетчеризации, пока есть свободная ёмкость (§2), вместо сегодняшнего `LIMIT 1`. Предикат выборки уже существует в `FindPendingSmsForDevice` (`queries/sms.sql:82-99`) — «устройству назначено явно (`device_id`/`sim_id`) ИЛИ не назначено никому», отсортировано `ORDER BY created_at ASC`; батчинг — это перевод запроса с `:one`/`LIMIT 1` на `:many`/`LIMIT $free_capacity`, где `free_capacity = capacity - active` считается тем же гейтом, что и §2 (свежо на каждый вызов, без резервации). Дальше — цикл по вернувшимся строкам: клейм каждой (`ClaimForDevice`, атомарный `UPDATE ... WHERE status='pending'`, §8) и отправка через существующий `task:send_sms` (`ws/hub.go:108-140`), без нового WS-сообщения-списка. `ORDER BY created_at ASC` нужно дополнить вторичным ключом (`, id ASC`) — иначе при совпадении `created_at` с точностью до микросекунды (маловероятно, но возможно под нагрузкой) Postgres не гарантирует порядок между такими строками между разными выполнениями запроса.

**Порядок отправки не требует сортировки на устройстве.** WS — один TCP-коннект, транспорт уже гарантирует порядок доставки сообщений. Раз сервер шлёт `task:send_sms` в том порядке, в котором вернул их запрос (`created_at ASC`), устройство просто обрабатывает задачи в порядке получения — как и сегодня. Передавать `created_at` в payload специально для переупорядочивания на устройстве не нужно: это добавляет вторую точку принятия решения о порядке без выигрыша, раз транспорт и так его сохраняет.

**Триггеры (§5) не меняются.** Ни один из 4 существующих триггеров не нужно ни убирать, ни переделывать — параллельная обработка нескольких SMS на устройстве появляется не из-за изменения того, когда вызывается диспетчеризация, а из-за того, что сам гейт (`active < capacity`) теперь пускает больше одной SMS в `processing`/`sent` одновременно. Любой триггер, сработав, попадает в тот же гейт и забирает `LIMIT free_capacity` — включая триггер «устройство отчиталось о статусе» (#2 в §5), который как и раньше подхватывает бэклог по мере освобождения места, просто теперь может забрать не одну SMS, а сколько влезло.

**Границы с балансировщиком (§4).** Батч для устройства D состоит из двух категорий: SMS с уже назначенным устройством (просто ждут капасити) и неназначенные SMS, которые ещё должен распределить балансировщик. Балансировщику нужно стать batch-aware — при раздаче сразу нескольких неназначенных SMS в одном проходе учитывать, сколько он уже виртуально отдал каждому устройству в этом же проходе, чтобы не выйти за его free capacity. Но финальный состав, порядок и размер батча — за атомарным клеймом (§8): только он видит актуальную free capacity в момент реальной попытки, с учётом гонок между инстансами (§7). Решение балансировщика — кандидат, а не резервация; клейм может забрать меньше, чем балансировщик предполагал.

---

## 4. Балансировка устройств

План: `docs/plans/2026-06-19-device-load-balancer.md`. Выбирает устройство для SMS, отправленной без явного `device_id` — один раз, в момент `SmsService.Send()`. Дальше работает штатная диспетчеризация (§5-§8) без изменений: выбранное устройство просто прописывается в `device_id` SMS.

**Кандидаты на выбор:** устройства онлайн И активные — фильтрация происходит один раз, до применения стратегии, а не внутри каждой стратегии отдельно.

**Стратегия — per-user настройка** (`users.balancer_strategy`, дефолт `random`): каждый пользователь платформы выбирает стратегию независимо для своего парка устройств.

### Стратегии и их состояние

| Стратегия | Логика | Состояние | Где хранится |
| --- | --- | --- | --- |
| `random` | случайное устройство из кандидатов | нет | — |
| `least_loaded` | устройство с наименьшей текущей загрузкой **в процентах** (`load / queue_capacity`, а не абсолютный `load`) | нет — читает текущую нагрузку, не хранит её | — |
| `round_robin` | циклический обход кандидатов в фиксированном порядке (по имени) | последнее выбранное устройство | `users.balancer_last_device_id` |
| `weighted_round_robin` | как `round_robin`, но устройство получает `balancer_weight` выборов подряд перед переходом к следующему | последнее выбранное устройство + счётчик подряд идущих выборов на нём | `users.balancer_last_device_id`, `users.balancer_current_count` |

Важно: `balancer_weight` (`devices.balancer_weight`) — это **настройка устройства**, не состояние стратегии. Она не изменяется в процессе работы балансировщика, задаётся пользователем и только читается `weighted_round_robin`. Хранится в backend БД, на самом Android-устройстве этого параметра нет — до мобильного приложения он не доходит.

Всё состояние балансировщика — только в БД, не в памяти сервера: обязательное условие, чтобы сервер оставался stateless (см. дорожную карту, задача stateless/multi-instance, §7).

**Почему `least_loaded` сравнивает проценты, а не абсолютный `load`:** `queue_capacity` — per-device настройка (§2, не реализована), у разных устройств может отличаться. Сравнение по сырому `load` нечестно между устройствами с разной ёмкостью: устройство `capacity=1000, load=500` (загружено на 50%) имеет больше свободных слотов, чем `capacity=2, load=0` (загружено на 0%), но абсолютное сравнение отдаст предпочтение первому — уже загруженному наполовину — просто потому что оно физически больше. Загрузка в процентах (`load / capacity`) сравнивает устройства относительно их же собственного администратором заданного потолка, а не в абсолютных слотах — это и есть смысл названия стратегии "least loaded". Метрика `load` при этом должна быть той же, что использует `queue_capacity`-гейт (`processing`+`sent`), не отдельным подсчётом.

---

## 5. Триггеры диспетчеризации

Список исчерпывающий — других мест, откуда вызывается `DispatchNextSmsForUser`/`DispatchNextSmsForDevice`, в кодовой базе нет (проверено `grep` по `internal/`).

| # | Триггер | Вызывает |
| --- | --- | --- |
| 1 | Создана новая SMS | `DispatchNextSmsForUser` |
| 2 | Устройство отчиталось о статусе | `DispatchNextSmsForUser` |
| 3 | Устройство подключилось по WS | `DispatchNextSmsForDevice` |
| 4 | Устройство реактивировано (`is_active: false → true`) | `DispatchNextSmsForUser` |

---

## 6. Маршрутизация SMS по устройствам

Диспетчеризация — не push-модель «Hub решает», а **event-driven**: каждое из нескольких точечных событий в бэкенде вызывает `SmsService.DispatchNextSmsForUser(userID)` или `SmsService.DispatchNextSmsForDevice(device)`, которые пытаются протолкнуть ровно одну SMS дальше. Очередь как таковая нигде не «крутится» — нет ни воркера, ни тикера, ни pg_cron job для неё.

```mermaid
flowchart TD
    T[Триггер: см. §5] --> C[SmsService.DispatchNextSmsForUser]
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

## 7. Алгоритм распределения SMS в multi-instance системе

Единый алгоритм из 4 стадий, применимый к любому триггеру (§5) — точка входа отличается от триггера к триггеру, но порядок стадий всегда сохраняется. §6 описывает частный, однопроцессный случай этого алгоритма; здесь — его обобщение на несколько инстансов backend'а за одним балансировщиком нагрузки. См. `docs/plans/2026-07-23-sms-mechanism-roadmap.md` (задача stateless/multi-instance).

### Стадии

| # | Стадия | Что делает | Где физически может выполняться |
| --- | --- | --- | --- |
| 1 | **Balance** | Определить парк устройств-кандидатов юзера и, для ещё неадресованных SMS, применить стратегию (§4) | любой инстанс — источник данных только БД |
| 2 | **Route** | Для каждого устройства из парка — определить, у какого инстанса физически открыт его WS, и передать выполнение туда | `NOTIFY` + локальная самопроверка на каждом инстансе (см. ниже) |
| 3 | **Claim** | Гейт капасити + атомарный батч-клейм (§2, §3, §8) | только инстанс-владелец WS-соединения |
| 4 | **Transport** | Цикл `SendSmsTask` по клеймленным строкам (§3) | только инстанс-владелец WS-соединения |

### Точки входа по триггерам (§5)

| Триггер | Вызывает | Устройство известно заранее? | Вход со стадии |
| --- | --- | --- | --- |
| 1. Создана новая SMS | `DispatchNextSmsForUser` | Нет | 1 |
| 2. Устройство отчиталось о статусе | `DispatchNextSmsForUser` | Формально да (кто отчитался), но вызов per-user — пересматривается весь парк | 1 |
| 3. Устройство подключилось по WS | `DispatchNextSmsForDevice` | Да, и это гарантированно локальный для текущего инстанса вызов — сам факт хендшейка происходит именно на нём | 3 (стадии 1 и 2 не нужны) |
| 4. Устройство реактивировано | `DispatchNextSmsForUser` | Нет | 1 |

То, что триггеры #2 и #4 пересматривают **весь** парк юзера (`DispatchNextSmsForUser`), а не только одно устройство, которое их вызвало — осознанное решение против простоя: иначе устройство, освободившее капасити или включённое обратно, могло бы забрать новую работу только для себя, а остальные онлайн-устройства того же юзера с свободной капасити ждали бы своего собственного триггера.

### Откуда берётся парк устройств — БД, а не `hub`

`DispatchNextSmsForUser` сегодня получает список устройств через `hub.ConnectedDevicesForUser` (`ws/hub.go:96-106`) — а это process-local `map`, видимый только тому инстансу, который его вызвал. Для триггеров #1/#2/#4, которые теперь per-user, это ломается в multi-instance напрямую: если устройства юзера разбросаны по разным инстансам, локальный `hub.conns` покажет только часть парка. Источником списка кандидатов на стадии 1 должна стать БД — тот же самый признак `devices.is_online AND is_active`, который уже использует балансировщик (§4, `is_online` выставляется парой `SetOnline`+`hub.Register`/`Unregister` в `ws/handler.go:112-113, 135-136`, то есть глобально видим независимо от того, какой инстанс держит сокет). Триггер #3 этой проблемы не имеет — он всегда локален по построению (WS-хендшейк физически принимает тот инстанс, который и должен его обработать).

### Порядок обхода парка на стадии 1

Раз #2/#4 теперь пересматривают весь парк при каждом срабатывании, важен порядок, в котором стадия 1 отдаёт устройства дальше — если он всегда одинаковый (например, порядок `map` или `id`), одно и то же устройство будет систематически выигрывать гонку за бэклог, и пересмотр парка не даст честности, ради которой его ввели. Стадия 1 должна отдавать кандидатов в порядке, который диктует выбранная стратегия (§4): `least_loaded` — от наименее загруженного, `round_robin`/`weighted_round_robin` — начиная со следующего по очереди.

### Маршрутизация к инстансу-владельцу (стадия 2)

Broadcast `NOTIFY` + локальная самопроверка на каждом инстансе, без реестра "какой инстанс что держит":

- Инстанс, дошедший до стадии 2 для устройства D, сначала проверяет свой **собственный** `hub.conns` — если D локально, идёт в стадию 3 сам, без сети.
- Если не нашёл — `NOTIFY sms_dispatch, '<device_id>'` (`pgx`, выделенное `LISTEN`-соединение вне пула — в стеке уже есть `jackc/pgx/v5` как основной драйвер).
- Все инстансы держат постоянный `LISTEN sms_dispatch`. Получив нотификацию, каждый проверяет свой `hub.conns` — нашёл D у себя, значит он и есть владелец, выполняет стадии 3-4 сам; не нашёл — молча игнорирует.

Владение устройством нигде не хранится и не может протухнуть — источник истины всегда живой, локальный `hub.conns` в момент проверки, а не запись в БД/реестре, которую нужно чистить при крэше инстанса. Корректность при этом не зависит от стадии 2 вообще: атомарный `UPDATE ... WHERE status='pending'` (§8) в любом случае не даст задвоить клейм, даже если по ошибке два инстанса одновременно решат, что владеют соединением — стадия 2 только избавляет от попытки писать в чужой/несуществующий локально сокет, к корректности отношения не имеет.

### Известные ограничения этой версии алгоритма

- **`NOTIFY` — fire-and-forget.** Если слушатель именно в момент пропустил окно (рестарт, переподключение к БД), сообщение теряется безвозвратно — восстановления по таймеру нет (осознанно, чтобы не заводить пятый, периodic-триггер в обход §5). SMS в этом редком случае ждёт следующего *не связанного* триггера (например, устройство само пришлёт статус по другой SMS) — см. §18.
- **`round_robin`/`weighted_round_robin` vs размер батча (§3).** Одно устройство может атомарно забрать сразу несколько неадресованных SMS за один клейм — это несколько "ходов" стратегии за раз, а не один, как предполагает строгая ротация. Пересмотр всего парка на триггерах #2/#4 снижает вероятность перекоса, но не устраняет его полностью. Решение не принято — см. §18.

---

## 8. Атомарность выбора устройства

`ClaimSmsForDevice` (`queries/sms.sql:101-104`) — это `UPDATE sms SET status='processing', device_took_id=$1 WHERE id=$2 AND status='pending'` c `:execrows`. Если несколько устройств одновременно проходят `DispatchNextSmsForDevice` и обоим `FindPendingForDevice` вернул одну и ту же неадресованную SMS (`device_id IS NULL`), выиграет только один `UPDATE` — второй получит `0` affected rows, `ClaimForDevice` вернёт `claimed=false`, и `DispatchNextSmsForDevice` тихо завершится без ошибки (`service/sms.go:126-129`). Гонка разрешается на уровне БД, не в Go.

---

## 9. Сценарий 1 — Устройство онлайн, всё ок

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

## 10. Сценарий 2 — Устройство офлайн

```mermaid
sequenceDiagram
    actor User
    participant API as HTTP API
    participant DeviceSvc as DeviceService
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
    API->>DeviceSvc: DeviceService.FindByToken(token)
    DeviceSvc-->>API: device
    API->>API: WS upgrade
    API->>Hub: hub.Serve(ctx, device, conn, panelURL, version, router, onStateChange)
    activate Hub
    Hub->>Hub: Register (+ SendConfig + SendDeviceState)
    Hub->>API: onStateChange(ctx, true)
    API->>DeviceSvc: DeviceService.SetOnline(deviceID, true)
    API->>Svc: DispatchNextSmsForDevice(device)
    Svc->>Svc: FindPendingForDevice → sms
    Svc->>Svc: ClaimForDevice → processing
    Svc->>Hub: hub.SendSmsTask
    Hub->>Device: WS task:send_sms
    Note over Hub: ping/pong + read-loop,\nблокируется, пока соединение живо
    deactivate Hub
```

---

## 11. Сценарий 3 — Устройство неактивно (IsActive = false)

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

    Note over User: SMS остаётся pending.<br/>Автоматической отправки не будет,<br/>пока не сработает один из триггеров §5<br/>(и устройство к тому моменту уже активно).
```

---

## 12. Сценарий 4 — Ошибка отправки (send_error)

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

## 13. Сценарий 5 — Последовательная очередь (несколько SMS на устройство)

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

> Обратите внимание: в текущей реализации `DispatchNextSmsForDevice` не проверяет, есть ли у устройства уже что-то в `processing` — она просто берёт следующий `pending` и клеймит его. Строгая последовательность «одна задача за раз» на практике держится за счёт того, что оба триггера (создание SMS и статус от устройства) почти всегда обрабатываются до того, как появится следующая SMS, а не за счёт явной блокировки. Это ровно та щель, которую должна закрыть будущая ёмкость очереди (см. §2).

---

## 14. Сценарий 6 — Отмена пользователем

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

## 15. Сценарий 7 — Устройство удалено, пока SMS в processing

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

> Это описание текущего `dev`. Per §5 «Не-триггеры» и §19 — этот сценарий целиком меняется в `worktree-device-unbind-sessions`: `ResetProcessingForDevice` и завершающий `DispatchNextSmsForUser` уходят, поведение при отвязке определяется стратегией.

---

## 16. Сценарий 8 — Устройство рвёт соединение, пока SMS в processing (известный пробел)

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
    Note over API,Svc: ResetProcessingForDevice НЕ вызывается —<br/>это делает только DeleteDevice (см. §15).<br/>SMS #1 остаётся в processing навсегда,<br/>пока устройство само не пришлёт<br/>PATCH /sms/#1 при следующем подключении.
```

Восстановление в норме происходит на стороне мобильного приложения (см. §17): если устройство успело локально получить результат от `SmsManager` до обрыва, статус персистится в локальной очереди и досылается при переподключении. Если обрыв произошёл до того, как устройство вообще успело получить/обработать `task:send_sms`, SMS зависает в `processing` без какого-либо автоматического восстановления на сервере.

---

## 17. Устойчивость на стороне устройства (mobile-kmp)

Параллельно с серверной логикой mobile-kmp держит собственный локальный outbox — `data/SmsQueue.kt`, файл на диске с `outgoing`/`incoming`/`activity`.

- **`SmsRepository.updateSmsStatus()`** (`data/SmsRepository.kt:18-36`) — при любом статусе (включая `sent` из `SmsSender` и `delivered`/`delivery_error` из `SmsBroadcast`) сначала пишет в локальную очередь (`queue.upsertOutgoing`), и только потом пытается `PATCH /sms/{id}` через `apiClient.updateSmsStatus`. Успех — запись удаляется из локальной очереди; неудача (нет сети) — запись остаётся на диске.
- Локальный guard по рангу статуса (`status.rank <= current.status.rank → return`) не даёt откатить или задублировать более поздний статус — зеркалит серверный `CanTransition`, но проверяется раньше, на устройстве.
- **`SmsRepository.syncAll()`** (`data/SmsRepository.kt:45-55`) — досылает всё, что осталось в локальной очереди (`outgoing` и `incoming`). Вызывается из `GatewayStore` при `GatewayAction.ConnectionEstablished` (`store/GatewayStore.kt:169`), то есть при каждом успешном (пере)подключении по WS.

Из этого следует важное уточнение к §16: если устройство успело выполнить `SmsManager.sendTextMessage()` до обрыва связи, статус `sent`/`send_error` не теряется — он лежит на диске и досылается при реконнекте. Зависание в `processing` навсегда возможно только если обрыв произошёл **до** того, как устройство успело обработать `task:send_sms` (сообщение не дошло, либо процесс убит до вызова `SmsSender.send`).

### Поведение при отвязке

Сегодня (`dev`) `unbind()` безусловно стирает `deviceId`/`deviceToken` локально (`clearDevice()`), независимо от того, прошёл ли DELETE-запрос. Если DELETE не дошёл (нет сети в момент отвязки) — телефон уже "забыл" привязку, а бэкенд об отвязке не узнал вообще: рассинхрон между локальным и серверным состоянием.

Новое поведение (`GatewayStore.kt`, `unbind()`):

- **DELETE не прошёл** — локальное состояние не трогается вообще, устройство продолжает считать себя привязанным, пользователь может повторить попытку отвязки позже.
- **DELETE прошёл** (или локальной привязки не было) — основной слот освобождается сразу (`clearDevice()`): экран новой привязки доступен немедленно, ждать нечего.
- **Если в локальной очереди (`SmsQueue.kt`, `outgoing`) остались недосланные записи** — старый токен не выбрасывается вместе с основным слотом, а переносится в отдельный "draining"-слот (`drainingSessions`) и в фоне продолжает досылаться (`SmsRepository.syncAll(overrideToken=...)`, раз в 5 секунд), пока локальная очередь для этого токена не опустеет — только тогда draining-сессия удаляется.
- Досылка работает, даже если телефон успел за это время перепривязаться к другому устройству/аккаунту — сервер аутентифицирует старый токен независимо от текущего владельца физического устройства (см. §19): статус привязывается к фиксированному на момент выпуска токена контексту, а не к "текущему" владельцу.
- **Индикация** (`GatewayForegroundService.kt`): пока идёт фоновая досылка, постоянное уведомление показывает отдельный текст ("Завершается отвязка устройства — досылается N"), а не обычный "подключено/не подключено" — иначе выглядело бы как зависшее приложение.

---

## 18. Известные ограничения текущего механизма

- Ёмкость очереди устройства нигде не проверяется — `ClaimForDevice` заберёт SMS независимо от того, сколько у устройства уже в `processing`/`sent` (см. §13). Планируется отдельной фичей `queue_capacity` (см. §2).
- `sms_delay` хранится в БД и показывается в панели, но нигде не применяется как пауза между отправками — ни в `DispatchNextSmsForDevice`, ни в mobile-kmp (`SmsSender.send()` — fire-and-forget, `scope.launch` без задержки).
- Обрыв WS-соединения без удаления устройства не освобождает зависшие `processing`-SMS на сервере — см. §16.
- `NOTIFY` для маршрутизации между инстансами (§7) — fire-and-forget, без периодического самовосстановления: пропущенная в момент рестарта/переподключения к БД нотификация теряется безвозвратно, SMS ждёт следующего не связанного триггера.
- `round_robin`/`weighted_round_robin` не сочетаются со строгой ротацией под батчингом (§3, §7) — одно устройство может атомарно забрать сразу несколько "ходов" стратегии за один клейм.

---

## 19. Стратегия обработки SMS при отвязке устройства

Отвязка устройства от аккаунта — это не то же самое, что физическое исчезновение устройства: сама физическая идентичность устройства переживает отвязку, меняется только принадлежность аккаунту. В момент отвязки у устройства может быть SMS, которая ещё не ушла (`pending`) — системе нужно решение, что с ней делать, а не просто оставить в подвешенном состоянии.

Это тот же принцип, что и балансировка (§4) — Strategy-паттерн, отдельная сущность, выбирается per-user. Только здесь стратегия отвечает не на вопрос "какое устройство выбрать для новой SMS", а на вопрос "что делать с уже адресованной, но ещё не отправленной SMS, когда её адресат перестал быть устройством этого пользователя".

### Стратегии

| Стратегия | Поведение |
| --- | --- |
| `reassign` (дефолт) | SMS освобождается от привязки к конкретному устройству и снова становится доступна для обычной диспетчеризации — как будто адреса никогда не было. Заберёт любое подходящее устройство пользователя, когда придёт его очередь. |
| `cancel` | SMS считается неактуальной вместе с устройством и отменяется — доставка не продолжается ни на одном другом устройстве. |
| `hold` | SMS продолжает "ждать" именно то устройство, которому была адресована — но если станет ясно, что оно больше не вернётся к этому пользователю, поведение деградирует до `reassign`: подхватит любое другое устройство. |

### Ключевой принцип — инкапсуляция в стратегии

Различие между тремя стратегиями целиком живёт **внутри самой стратегии** как отдельной сущности — общий механизм диспетчеризации (§5-§8) не содержит ветвлений по типу "а что если устройство отвязано". Стратегия просто вызывается в нужных точках, и именно она решает, что в итоге происходит с конкретной SMS. Диспетчеризация остаётся полностью exhaustive относительно триггеров (§5), не разрастаясь условной логикой под каждую стратегию отвязки.

Стратегия касается только `pending` SMS — то есть ещё не переданной устройству работы. Уже взятая в работу (`processing`/`sent`) SMS — отдельный, ортогональный вопрос: устройство, которое её забрало, должно иметь возможность довести дело до конца (отчитаться о статусе) независимо от того, что стало с его принадлежностью аккаунту после этого.
