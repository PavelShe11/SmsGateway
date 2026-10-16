-- Инварианты после затухания нагрузки. Нарушение = провал при любых цифрах.
--   psql ... -At -v since='2026-10-16 12:00:00' -v created=1234 -f perf/invariants.sql
\set ON_ERROR_STOP on
WITH lt AS (SELECT id FROM users WHERE email LIKE 'lt-%@loadtest.local')
SELECT 'outgoing sms in pending/processing', count(*)
FROM sms
WHERE direction = 'outgoing' AND status IN ('pending', 'processing') AND user_id IN (SELECT id FROM lt)
UNION ALL
SELECT 'created by k6 vs found in db', abs(count(*) - :created)
FROM sms
WHERE direction = 'outgoing' AND created_at >= :'since'::timestamp AND user_id IN (SELECT id FROM lt);
