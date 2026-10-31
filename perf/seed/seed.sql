-- Заливка нагрузочных данных. Выполняет пользователь: make perf-seed
-- Аккаунты 0 (100 устройств), 1–10 (по 30), 11–130 (по 5). История SMS за 90 дней.
-- Повторный запуск безопасен: существующие аккаунты и их данные пропускаются.
-- Параметр: psql -v webhook_delay=<мс> (по умолчанию 0).
\set ON_ERROR_STOP on
\if :{?webhook_delay}
\else
\set webhook_delay 0
\endif
BEGIN;

CREATE TEMP TABLE lt_acc AS
SELECT a,
       COALESCE(u.id, gen_random_uuid()) AS id,
       CASE WHEN a = 0 THEN 1000000 WHEN a <= 10 THEN 5000 ELSE 2000 END AS history
FROM generate_series(0, 130) AS a
LEFT JOIN users u ON u.email = 'lt-' || a || '@loadtest.local';

INSERT INTO users (id, email)
SELECT id, 'lt-' || a || '@loadtest.local' FROM lt_acc
ON CONFLICT DO NOTHING;

INSERT INTO sessions (user_id, token_hash, expires_at)
SELECT id, encode(sha256(convert_to('lt-session-' || a, 'UTF8')), 'hex'), now() + interval '365 days'
FROM lt_acc a0
WHERE NOT EXISTS (SELECT 1 FROM sessions x WHERE x.user_id = a0.id);

INSERT INTO api_keys (user_id, name, key_hash)
SELECT id, 'loadtest', encode(sha256(convert_to('lt-key-' || a, 'UTF8')), 'hex')
FROM lt_acc a0
WHERE NOT EXISTS (SELECT 1 FROM api_keys x WHERE x.user_id = a0.id);

-- Вебхуки у ~30 % аккаунтов, сразу активные (is_active по умолчанию true); шаг верификации пропущен.
INSERT INTO webhooks (user_id, url, events)
SELECT id, 'http://webhook-stub:8080/delay/' || :'webhook_delay',
       ARRAY['sms:created', 'sms:status', 'sms:received']
FROM lt_acc a0 WHERE a % 10 < 3
  AND NOT EXISTS (SELECT 1 FROM webhooks x WHERE x.user_id = a0.id);

INSERT INTO sms (user_id, message, correspondent_phone_number, direction, status, created_at, updated_at)
SELECT acc.id,
       'history ' || g,
       '+79' || lpad(floor(random() * 1e9)::bigint::text, 9, '0'),
       x.dir::sms_direction,
       CASE WHEN x.dir = 'incoming' THEN 'received'
            ELSE (ARRAY['delivered','delivered','delivered','delivered','delivered','delivered',
                        'delivered','delivered','send_error','delivery_error'])[1 + floor(random() * 10)::int]
       END,
       x.ts,
       x.ts + interval '5 seconds'
FROM lt_acc acc
CROSS JOIN LATERAL generate_series(1, CASE WHEN EXISTS (SELECT 1 FROM sms s WHERE s.user_id = acc.id)
                                           THEN 0 ELSE acc.history END) AS g
CROSS JOIN LATERAL (SELECT CASE WHEN g % 10 = 0 THEN 'incoming' ELSE 'outgoing' END AS dir,
                           now() - random() * interval '90 days' AS ts) AS x;

COMMIT;
ANALYZE sms;
