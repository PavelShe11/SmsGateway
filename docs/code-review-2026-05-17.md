# Code Review: ветка `dev` → `master` (2026-05-17)

**Диапазон коммитов:** `d87f812` → `f312041`  
**Scope:** Backend Go (Gin + sqlc + PostgreSQL)

---

## Что сделано хорошо

- Гексагональная архитектура применена корректно: интерфейсы как порты, репозитории как адаптеры, `entity`-слой без инфраструктурных зависимостей.
- DI-контейнер с lazy-инициализацией через методы; graceful shutdown через `closer`-паттерн.
- Auth middleware корректно использует `errors.Is` для доменных ошибок.
- bcrypt/sha256 хеширование применяется последовательно для всех чувствительных токенов.
- Фильтрация по `user_id` в репозиториях устройств защищает от межпользовательского доступа.
- sqlc workflow соблюдён — автогенерированные файлы в `sqlcdb/` не редактируются вручную.

---

## Критические проблемы

### 1. Race condition двойной отправки SMS

**Файлы:** `internal/infra/inbound/ws/hub.go`, `internal/infra/outbound/postgres/queries/sms.sql`

**Суть:** `FindPendingSmsForDevice` читает `pending` SMS без блокировки на уровне БД. При нескольких онлайн-устройствах у одного пользователя все вызывают `FindPendingSmsForDevice` одновременно и получают одну и ту же строку → дублирование отправки SMS.

**Почему важно знать:** классическая TOCTOU-проблема для очередей — check-then-act без атомарности. PostgreSQL решает это паттерном `SELECT ... FOR UPDATE SKIP LOCKED`.

**Правильное решение:**
```sql
-- Атомарно захватить SMS: один UPDATE совмещает поиск и пометку
UPDATE sms
SET status = 'processing', device_took_id = $2, updated_at = NOW()
WHERE id = (
    SELECT s.id FROM sms s
    LEFT JOIN sims sim ON sim.id = s.sim_id
    WHERE s.user_id = $1
      AND s.direction = 'outgoing'
      AND s.status = 'pending'
      AND (...)
    ORDER BY s.created_at ASC
    LIMIT 1
    FOR UPDATE SKIP LOCKED  -- другие транзакции пропустят заблокированную строку
)
RETURNING ...;
```

`FOR UPDATE SKIP LOCKED` означает: если строка уже захвачена конкурентной транзакцией — пропустить и взять следующую. Это безопасно для очередей задач.

---

### 2. IDOR: устройство может удалить другие устройства пользователя

**Файл:** `internal/infra/inbound/http/handler/devices.go:261`

**Суть:** `DELETE /devices/:device_id` при аутентификации через device token берёт `userID` из токена аутентифицированного устройства, но `device_id` из URL-параметра — никак не проверяется, что удаляется именно себя. Device A может удалить Device B того же пользователя.

**Почему важно знать:** IDOR (Insecure Direct Object Reference) — OWASP Top 10. Авторизация должна проверять не только "принадлежит ли ресурс пользователю", но и "какие именно ресурсы вправе изменять этот субъект". Device token — узкоограниченный credential, его scope должен ограничиваться только самим устройством.

**Правильное решение:**
```go
if deviceVal, exists := c.Get("device"); exists {
    device := deviceVal.(*entity.Device)
    if device.ID != id {  // устройство может удалять только себя
        shared.RespondInvalidRequest(c, "device can only delete itself")
        return
    }
    userID = device.UserID
}
```

---

### 3. `UpdateSmsDeviceTook` без фильтра `user_id`

**Файл:** `internal/infra/outbound/postgres/queries/sms.sql:27`

**Суть:** `UPDATE sms ... WHERE id = $5` — нет проверки владельца. В текущем коде перед вызовом делается `GetByID(..., device.UserID)` для проверки, но это TOCTOU — две операции не атомарны. При рефакторинге этот UPDATE может быть вызван без предварительной проверки.

**Почему важно знать:** SQL-запросы, изменяющие данные, должны содержать `user_id`-фильтр как invariant, а не полагаться на вызывающий код. Defence in depth.

**Правильное решение:**
```sql
UPDATE sms SET ... WHERE id = $5 AND user_id = $6;
```

---

### 4. CORS: wildcard origin + credentials

**Файл:** `internal/infra/inbound/http/router.go:34-39`

**Суть:**
```go
AllowOriginFunc:  func(origin string) bool { return true },
AllowCredentials: true,
```
Браузер запрещает `Access-Control-Allow-Origin: *` вместе с `Access-Control-Allow-Credentials: true` — но Gin отражает конкретный origin из запроса вместо `*`, что обходит это ограничение. Итог: любой сайт в интернете может делать авторизованные запросы от имени залогиненного пользователя (CSRF).

**Почему важно знать:** `AllowCredentials: true` кардинально меняет семантику CORS — нельзя использовать wildcard origin. Всегда нужен явный список доверенных origins.

**Правильное решение:** `ALLOWED_ORIGINS` env var (comma-separated), по умолчанию `*` только для локальной разработки.

---

## Важные проблемы

### 5. Stale context в WS disconnect defer

**Файл:** `internal/infra/inbound/ws/handler.go:48,64`

**Суть:** `ctx := c.Request.Context()` отменяется Go runtime при закрытии TCP-соединения. Defer на disconnection использует этот уже-отменённый контекст для `SetOnline(false)` → DB-вызов получает cancelled context → устройство остаётся `is_online = true` в БД до следующего подключения.

**Почему важно знать:** `c.Request.Context()` — контекст жизни HTTP-запроса/соединения, не процесса. Cleanup-операции (особенно disconnect-логика) должны использовать `context.Background()` или контекст с отдельным таймаутом.

**Правильное решение:**
```go
defer func() {
    if device != nil {
        h.hub.Unregister(device.ID)
        _ = h.deviceSvc.SetOnline(context.Background(), device.ID, false)
    }
}()
```

---

### 6. Нет allowlist допустимых статусов для device-пути

**Файл:** `internal/infra/inbound/http/handler/sms.go:308`

**Суть:** Device может выставить любой статус SMS через `PATCH /sms/:id`, включая `'pending'` (повторная постановка в очередь) или произвольные строки.

**Правильное решение:** явный allowlist:
```go
allowedDeviceStatuses := map[string]bool{"sent": true, "failed": true, "canceled": true}
if !allowedDeviceStatuses[req.Status] {
    shared.RespondInvalidRequest(c, "invalid status for device")
    return
}
```

---

### 7. Нет ограничения `page_size`

**Файл:** `internal/infra/inbound/http/handler/sms.go:397`

**Суть:** `page_size` только >= 1, нет верхней границы. `page_size=1000000` создаёт `LIMIT 1000000`. Дополнительно: `pageOffset = (page-1) * pageSize` в `int32` переполнится при `page=100000, page_size=200`.

**Правильное решение:** cap `page_size <= 200`, `page <= 10000`.

---

### 8. TOCTOU в `SendRestartCommand`

**Файл:** `internal/infra/inbound/ws/hub.go:49-73`

**Суть:** RLock-проверка → release → WriteLock. Между двумя lock-секциями устройство может отключиться — используется устаревший указатель. Уже частично исправлено (есть повторная проверка под WriteLock), но первая RLock-проверка избыточна и создаёт ложное ощущение безопасности.

**Правильное решение:** убрать первый RLock-блок, делать единственную проверку под WriteLock.

---

### 9. Нарушение архитектуры: `SmsHandler` импортирует `ws.Hub` напрямую

**Файл:** `internal/infra/inbound/http/handler/sms.go:11,36`

**Суть:**
```go
ws "github.com/.../infra/inbound/ws"
// ...
hub *ws.Hub  // конкретный тип, не интерфейс
```
Нарушает гексагональную архитектуру — два inbound-адаптера напрямую зависят друг от друга. В коде есть TODO-комментарий об этом.

**Почему важно знать:** интерфейсы как порты — основной паттерн гексагональной архитектуры. Конкретные реализации инфраструктурных компонентов никогда не должны импортироваться напрямую между адаптерами.

**Правильное решение:** определить `SmsHubInterface` с одним методом `SendNextSms` в пакете handler, как уже сделано для `DeviceHubInterface`.

---

### 10. Неправильная логика сортировки в SQL

**Файл:** `internal/infra/outbound/postgres/queries/sms.sql:53-56`

**Суть:**
```sql
ORDER BY
    CASE WHEN @sort_desc::bool THEN NULL END,
    CASE WHEN @sort_desc::bool THEN s.created_at END DESC,
    s.created_at ASC  -- всегда активен, конфликтует с предыдущим
```
При `sort_desc=true` оба выражения (`DESC` и `ASC`) активны. Работает случайно (DESC-ключ побеждает на уникальных значениях), но семантика не выражена явно.

**Правильное решение:**
```sql
ORDER BY
    CASE WHEN @sort_desc::bool THEN s.created_at END DESC NULLS LAST,
    CASE WHEN NOT (@sort_desc::bool) THEN s.created_at END ASC NULLS LAST
```

---

## Незначительные проблемы

### 11. Binding code хранится в открытом виде

**Файл:** `internal/infra/outbound/postgres/repo/binding_code_repo.go`

8-символьный код привязки устройства хранится plaintext. Живёт 10 минут → риск низкий, но нарушает единую политику хеширования (bcrypt для session, device_token, OTP, API key).

---

### 12. Device token в query param попадает в access logs

**Файл:** `internal/infra/inbound/ws/handler.go:51`

`/ws?token=...` — query params логируются nginx/haproxy в открытом виде. Это архитектурное решение из спецификации, но стоит либо документировать явно, либо настроить маскировку в логах.

---

### 13. `deviceOrUserAuth` не вызывает `c.Next()` явно

**Файл:** `internal/infra/inbound/http/router.go:105`

```go
func deviceOrUserAuth(deviceTokenMW, userMW gin.HandlerFunc) gin.HandlerFunc {
    return func(c *gin.Context) {
        if ... { deviceTokenMW(c) } else { userMW(c) }
        // нет c.Next()
    }
}
```
Работает потому что внутренние middleware вызывают `c.Next()`, но обёртка должна явно передавать управление цепочке Gin.

---

### 14. Незакрытые TODO в продакшн-коде

`cmd/app/main.go:33-36`, `handler/sms.go:29-31` — открытые TODO о транзакциях, индексах и удалении прямой зависимости на `ws.Hub`.

---

### 15. `int32` overflow при пагинации

**Файл:** `internal/infra/outbound/postgres/repo/sms_repo.go:149`

```go
pageOffset := (params.Page - 1) * params.PageSize  // оба int32
```
`page=100000, page_size=200` → произведение ~20M, что выходит за `int32` (~2.1B). Реально достижимо только при отсутствии cap на page. Решается cap'ом в хендлере (Task 6) или явным приведением к int64.

---

## Итоговая оценка

**Фундамент надёжный.** Архитектурные решения, DI, middleware — сделаны правильно.

**Перед продакшном обязательно исправить:** пп. 1, 2, 3, 4 (critical) + пп. 5, 6 (important).

**Ключевые уроки:**
- Очереди задач в конкурентной среде требуют атомарного claim (`SELECT FOR UPDATE SKIP LOCKED`)
- IDOR: авторизация по `user_id` ≠ авторизация операции (`device может удалять только себя`)
- CORS + credentials: wildcard origin запрещён — нужен явный allowlist
- Cleanup в defer: `c.Request.Context()` отменяется при закрытии соединения → использовать `context.Background()`
- SQL-запросы должны содержать ownership-фильтр как инвариант, независимо от вызывающего кода
