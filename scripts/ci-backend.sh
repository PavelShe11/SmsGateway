#!/usr/bin/env bash
set -euo pipefail
cleanup() {
  status=$?
  if (( status != 0 )); then
    docker logs ci-api 2>&1 || true
    docker logs ci-db 2>&1 || true
  fi
  docker rm -f ci-api ci-db >/dev/null 2>&1 || true
  exit "$status"
}
trap cleanup EXIT

docker build --target final -t ci-backend ./backend
docker build -t ci-postgres ./backend/postgres
docker run -d --name ci-db --network host \
  -e POSTGRES_DB=ci -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=ci \
  ci-postgres -c cron.launch_active_jobs=off
ready=false
for attempt in {1..60}; do
  if docker exec -e PGPASSWORD=ci ci-db psql -h 127.0.0.1 -U postgres -d ci -Atc \
    "SELECT 1 FROM pg_extension WHERE extname='pg_cron'" 2>/dev/null | grep -qx 1; then
    ready=true
    break
  fi
  sleep 1
done
[[ "$ready" == true ]]

docker run -d --name ci-api --network host \
  -e SERVER_PORT=8080 -e DB_HOST=127.0.0.1 -e DB_PORT=5432 \
  -e DB_NAME=ci -e DB_USER=postgres -e DB_PASSWORD=ci \
  -e SMTP_HOST=127.0.0.1 -e SMTP_PORT=1025 -e SMTP_USER=ci \
  -e SMTP_PASS=ci -e SMTP_FROM=ci@example.invalid \
  -e API_URL=http://localhost/api -e PANEL_URL=http://localhost \
  -e WEBHOOK_SIGNING_KEY=ci-only-key-not-used-outside-tests \
  ci-backend
ready=false
for attempt in {1..60}; do
  if curl --fail --silent http://127.0.0.1:8080/health >/dev/null; then
    ready=true
    break
  fi
  sleep 1
done
[[ "$ready" == true ]]
docker stop ci-api
# Регистрация cron нужна тестам, выполнение фоновых задач меняет их данные.
[[ "$(docker exec ci-db psql -U postgres -d ci -Atc \
  "SELECT count(*) FROM cron.job WHERE jobname='cleanup-binding-sessions'")" == 1 ]]
export TEST_DATABASE_URL='postgres://postgres:ci@127.0.0.1:5432/ci?sslmode=disable'
cd backend
go test -count=1 -p=1 -v ./...
go build ./cmd/app
