#!/usr/bin/env bash
# Нагрузочный прогон. Выполняет пользователь.
#   perf/run.sh <smoke|load|soak|spike|failover|stress-prod|stress-free|scalability> [инстансов, по умолчанию 2]
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; . ./.env; set +a

NAME=${1:?usage: $0 <test> [instances]}
export INSTANCES=${2:-2}
TEST=${NAME%%-*} # stress-prod → stress

export LT_USER_RPS=100000 LT_USER_BURST=100000
[ "$NAME" = stress-prod ] && { LT_USER_RPS=20; LT_USER_BURST=40; }
export LT_TRACE_RATIO=${LT_TRACE_RATIO:-0.01}
export LT_TRACE_MODE=${LT_TRACE_MODE:-sampled}
export LT_OTLP_ENDPOINT=http://tempo:4318
case "$LT_TRACE_MODE" in
  sampled) ;;
  problems) LT_TRACE_RATIO=1; LT_OTLP_ENDPOINT=http://perf-traces:4318 ;;
  *) echo 'LT_TRACE_MODE: ожидается sampled или problems' >&2; exit 1 ;;
esac
export SPIKE_VUS=${SPIKE_VUS:-1000}

case "$TEST" in
  smoke) BIND_SEC=40; ACCOUNTS=11,12 ;;
  failover)
    if [ "$INSTANCES" != 2 ]; then echo 'failover требует ровно 2 инстанса' >&2; exit 1; fi
    BIND_SEC=20; ACCOUNTS=0 ;;
  *)     BIND_SEC=120; ACCOUNTS= ;;
esac
DRAIN_SEC=60
BURST_AT=$((BIND_SEC + 360))
KILL_AT=$((BIND_SEC + 660))
if [ "$TEST" = failover ]; then DRAIN_SEC=10; KILL_AT=$((BIND_SEC + 30)); fi

ID="$NAME-i$INSTANCES-$(date +%Y%m%d-%H%M%S)"
OUT=perf/results/$ID
mkdir -p "$OUT"
mkdir -p perf/results/webhook-stub
COMPOSE="docker compose -f docker-compose.yaml -f docker-compose.observability.yaml -f docker-compose.loadtest.yaml"
psqlx() { $COMPOSE exec -T sms-gateway-db psql -U "$DB_USER" -d "$DB_NAME" "$@"; }

. perf/monitor.sh
start_metrics

if [ "$LT_TRACE_MODE" = problems ]; then
  $COMPOSE up -d perf-traces
fi
$COMPOSE up -d --build --scale sms-gateway-service="$INSTANCES"
perf/snapshot.sh restore # данные из снимка, pg_stat_statements обнулён, backend перезапущен
until curl -fs http://localhost/api/health >/dev/null; do sleep 1; done
export WEBHOOK_SIGNING_KEY
psqlx -c 'COPY (SELECT id, user_id, url FROM webhooks) TO STDOUT WITH CSV' | python3 perf/webhook-stub/export_secrets.py
curl -fsS -X POST http://localhost:18080/reset

{
  git rev-parse HEAD
  $COMPOSE ps --format '{{.Name}} {{.Image}}'
  $COMPOSE config | grep -E 'RATE_LIMIT|OTEL_TRACES_SAMPLER_ARG|healthcheck\.(interval|timeout)|passivehealthcheck|dialTimeout|attempts|initialInterval'
  cat config/dynamic/middlewares.yml config/dynamic/services.yml
  docker info --format 'cpus={{.NCPU}} mem={{.MemTotal}}'
} > "$OUT/env.txt"

SINCE=$(date -u +'%Y-%m-%dT%H:%M:%SZ')
if [ -n "$METRICS_PID" ] && ! kill -0 "$METRICS_PID" 2>/dev/null; then
  cat "$OUT/host.log" >&2
  exit 1
fi
if [ "$TEST" = spike ] || [ "$TEST" = failover ]; then
  (
    until grep -q 'params {' "$OUT/k6.log" 2>/dev/null; do sleep 1; done
    sleep "$KILL_AT"
    date -u +%FT%TZ > "$OUT/kill.txt"
    docker kill "$($COMPOSE ps -q sms-gateway-service | head -1)" > "$OUT/killed-container.txt"
  ) &
  KILL_PID=$!
fi

set +e
$COMPOSE run --rm -T \
  -e TEST="$TEST" -e TEST_ID="$ID" -e ACCOUNTS="$ACCOUNTS" -e BIND_SEC="$BIND_SEC" \
  -e SPIKE_BURST_AT="$BURST_AT" -e SPIKE_KILL_AT="$KILL_AT" \
  -e DRAIN_SEC="$DRAIN_SEC" -e SPIKE_VUS="$SPIKE_VUS" -e LT_TRACE_MODE="$LT_TRACE_MODE" \
  -e LT_INSTANCES="$INSTANCES" -e LT_USER_RPS="$LT_USER_RPS" -e LT_TRACE_RATIO="$LT_TRACE_RATIO" \
  k6 run -o experimental-prometheus-rw --tag testid="$ID" /scripts/main.js 2>&1 | tee "$OUT/k6.log"
K6_RC=${PIPESTATUS[0]}
set -e
if [ -n "$KILL_PID" ]; then
  if [ -f "$OUT/killed-container.txt" ]; then
    wait "$KILL_PID" || K6_RC=1
  else
    kill "$KILL_PID" 2>/dev/null || true
    wait "$KILL_PID" 2>/dev/null || true
    echo 'ошибка: прогон завершился до остановки инстанса' >&2
    K6_RC=1
  fi
  KILL_PID=
fi
if [ "$TEST" = failover ]; then
  $COMPOSE logs --no-color --since "$SINCE" traefik > "$OUT/traefik.log"
fi

psqlx -c "COPY (SELECT calls, round(total_exec_time) AS total_ms, round(mean_exec_time::numeric, 2) AS mean_ms, rows, left(query, 200) AS query FROM pg_stat_statements ORDER BY total_exec_time DESC LIMIT 30) TO STDOUT WITH CSV HEADER" > "$OUT/pg_stat_statements.csv"

# summary.json k6 пишет в /results/$ID внутри контейнера = $OUT на хосте (volume ./perf/results:/results)
CREATED=$(jq -r '.metrics.sms_created.values.count // .metrics.sms_created.count // 0' "$OUT/summary.json" 2>/dev/null || true)
case "$CREATED" in
  ''|*[!0-9]*) echo "ошибка: не удалось прочитать sms_created из $OUT/summary.json (CREATED='$CREATED'); k6 rc=$K6_RC" >&2; exit 1 ;;
esac
# Хвост очереди доезжает уже после k6 (e2e в тяжёлых прогонах — минуты): ждём, пока исходящие
# нагрузочных аккаунтов уйдут из pending/on_device; по таймауту проверка скажет, что осталось.
DRAIN_MAX=${DRAIN_MAX:-300}
for ((i = 0; i < DRAIN_MAX; i += 5)); do
  LEFT=$(psqlx -At -c "SELECT count(*) FROM sms WHERE direction = 'outgoing' AND status IN ('pending', 'on_device') AND user_id IN (SELECT id FROM users WHERE email LIKE 'lt-%@loadtest.local')")
  [ "$LEFT" = 0 ] && break
  sleep 5
done
psqlx -At -v since="$SINCE" -v created="$CREATED" -f - < perf/invariants.sql | tee "$OUT/invariants.txt"
curl -fsS http://localhost:18080/stats > "$OUT/webhook-receiver.json"
BAD=$(awk -F'|' '{ s += $2 } END { print s + 0 }' "$OUT/invariants.txt")

echo "k6 exit=$K6_RC, нарушений инвариантов=$BAD, результаты: $OUT"
[ "$K6_RC" -eq 0 ] && [ "$BAD" -eq 0 ]
