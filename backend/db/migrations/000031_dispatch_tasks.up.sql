-- Задача означает «пройдись по аккаунту», а не «отправь эту SMS»: проход разбирает
-- всю очередь pending аккаунта целиком (docs/sms-dispatch-design.md §7).
CREATE TABLE dispatch_tasks (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status          TEXT NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'running', 'failed')),
    attempts        INT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    lease_until     TIMESTAMPTZ,
    last_error      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    failed_at       TIMESTAMPTZ
);

-- Не больше одной ожидающей задачи на аккаунт. Индекс частичный намеренно: рядом с
-- running должна вставляться новая queued (условия изменились после старта прохода),
-- а строки failed — журнал, их число не ограничено.
CREATE UNIQUE INDEX idx_dispatch_tasks_queued_user
    ON dispatch_tasks (user_id) WHERE status = 'queued';

-- Под запрос воркера: он берёт только queued, чей срок подошёл. Журнал failed в
-- индекс не попадает и его не раздувает.
CREATE INDEX idx_dispatch_tasks_queued_due
    ON dispatch_tasks (next_attempt_at) WHERE status = 'queued';

-- Под проверку «у аккаунта уже идёт проход» в том же запросе воркера.
CREATE INDEX idx_dispatch_tasks_running_user
    ON dispatch_tasks (user_id) WHERE status = 'running';
