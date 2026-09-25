CREATE TABLE webhooks (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    url              TEXT NOT NULL,
    events           TEXT[] NOT NULL,
    is_active        BOOLEAN NOT NULL DEFAULT true,
    -- Последняя доставка живёт на строке вебхука, а не выбирается из очереди:
    -- дизайн показывает только её, лога доставок наружу нет, а очередь чистится.
    last_status_code INT,
    last_attempt_at  TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Пара (user_id, url) уникальна не ради гигиены: токен верификации и секрет
-- подписи выводятся именно из неё, и два вебхука на один URL получили бы
-- одинаковые значения, то есть перестали бы быть разными сущностями.
CREATE UNIQUE INDEX idx_webhooks_user_url ON webhooks(user_id, url);
CREATE INDEX idx_webhooks_user_id ON webhooks(user_id);

CREATE TABLE webhook_deliveries (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    webhook_id       UUID NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
    event            TEXT NOT NULL,
    payload          JSONB NOT NULL,
    occurred_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    attempts         INT NOT NULL DEFAULT 0,
    next_attempt_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    delivered_at     TIMESTAMPTZ,
    failed_at        TIMESTAMPTZ,
    last_status_code INT
);

-- Частичный индекс под единственный запрос воркера: он всегда берёт только
-- неоконченные строки, чей срок подошёл. Доставленные в индекс не попадают
-- вовсе, поэтому он не растёт вместе с историей.
CREATE INDEX idx_webhook_deliveries_pending
    ON webhook_deliveries (next_attempt_at)
    WHERE delivered_at IS NULL AND failed_at IS NULL;
