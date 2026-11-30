#!/usr/bin/env bash
set -euo pipefail
source scripts/contract-stand.sh
trap cleanup EXIT
docker build --target final -t ci-backend ./backend
start_stand . ci-backend
docker stop "$stand_api"
# Регистрация cron нужна тестам, выполнение фоновых задач меняет их данные.
[[ "$(docker exec "$CONTRACT_DB_CONTAINER" psql -U postgres -d ci -Atc \
  "SELECT count(*) FROM cron.job WHERE jobname='cleanup-binding-sessions'")" == 1 ]]
export TEST_DATABASE_URL="postgres://postgres:ci@$(docker port "$CONTRACT_DB_CONTAINER" 5432/tcp)/ci?sslmode=disable"
cd backend
go test -count=1 -p=1 -v ./...
go build ./cmd/app
