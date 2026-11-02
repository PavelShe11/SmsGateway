#!/usr/bin/env bash
# Эталонный снимок данных БД стенда. Выполняет пользователь.
#   perf/snapshot.sh dump      после заливки seed.sql
#   perf/snapshot.sh restore   перед каждым прогоном (число инстансов — переменная INSTANCES)
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; . ./.env; set +a

COMPOSE="docker compose -f docker-compose.yaml -f docker-compose.observability.yaml -f docker-compose.loadtest.yaml"
DUMP=perf/snapshot/baseline.dump
psqlx() { $COMPOSE exec -T sms-gateway-db psql -U "$DB_USER" -d "$DB_NAME" -v ON_ERROR_STOP=1 "$@"; }

case "${1:-}" in
dump)
  mkdir -p perf/snapshot
  $COMPOSE exec -T sms-gateway-db pg_dump -U "$DB_USER" -d "$DB_NAME" -Fc --data-only -n public -T schema_migrations > "$DUMP"
  ls -lh "$DUMP"
  ;;
restore)
  # Снимок data-only не содержит миграций: проверяем колонку до TRUNCATE.
  dump_columns=$($COMPOSE exec -T sms-gateway-db pg_restore -f - --data-only --table=webhook_deliveries < "$DUMP" |
    awk '/^COPY public\.webhook_deliveries / && !found { print; found=1 }')
  db_columns=$(psqlx -At -c "SELECT string_agg(column_name, ',') FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'webhook_deliveries' AND column_name IN ('occurred_at', 'create_at')")
  if [[ ( "$dump_columns" != *occurred_at* && "$dump_columns" != *create_at* ) || ( "$dump_columns" == *occurred_at* && "$db_columns" != occurred_at ) || ( "$dump_columns" == *create_at* && "$db_columns" != create_at ) ]]; then
    echo "ошибка: схема снимка webhook_deliveries несовместима с текущей БД; восстановление отменено до очистки данных" >&2
    exit 1
  fi
  $COMPOSE stop sms-gateway-service
  tables=$(psqlx -At -c "SELECT string_agg(quote_ident(tablename), ',') FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'schema_migrations'")
  psqlx -c "TRUNCATE $tables RESTART IDENTITY CASCADE" -c "SELECT pg_stat_statements_reset()"
  $COMPOSE exec -T sms-gateway-db pg_restore -U "$DB_USER" -d "$DB_NAME" --data-only --disable-triggers < "$DUMP"
  $COMPOSE up -d --scale sms-gateway-service="${INSTANCES:-2}" sms-gateway-service
  ;;
*)
  echo "usage: $0 dump|restore" >&2
  exit 1
  ;;
esac
