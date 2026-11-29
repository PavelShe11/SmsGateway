#!/usr/bin/env bash
set -euo pipefail
stand_name="compat-$$-$RANDOM"
CONTRACT_DB_CONTAINER="$stand_name-db"
stand_api="$stand_name-api"
stand_panel="$stand_name-panel"
stand_files=$(mktemp -d)
cleanup() {
  status=$?
  if (( status != 0 )); then
    docker logs --tail 50 "$stand_api" 2>&1 || true
    docker logs --tail 30 "$CONTRACT_DB_CONTAINER" 2>&1 || true
  fi
  docker rm -fv "$stand_panel" "$stand_api" "$CONTRACT_DB_CONTAINER" >/dev/null 2>&1 || true
  docker network rm "$stand_name" >/dev/null 2>&1 || true
  rm -rf "$stand_files"
  exit "$status"
}
start_stand() {
  docker network create "$stand_name" >/dev/null
  local postgres_image
  if [[ -n "${LOCAL_POSTGRES_IMAGE:-}" ]]; then
    postgres_image=$LOCAL_POSTGRES_IMAGE
  else
    postgres_image=$(docker build -q "$1/backend/postgres")
  fi
  export CONTRACT_CALLBACK_CERT="$stand_files/callback.pem" CONTRACT_CALLBACK_KEY="$stand_files/callback.key"
  openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj '/CN=host.docker.internal' \
    -addext 'subjectAltName=DNS:host.docker.internal' \
    -keyout "$CONTRACT_CALLBACK_KEY" -out "$CONTRACT_CALLBACK_CERT" 2>/dev/null
  docker run -d --name "$CONTRACT_DB_CONTAINER" --network "$stand_name" --network-alias db -p 127.0.0.1::5432 \
    -e POSTGRES_DB=ci -e POSTGRES_USER=postgres -e POSTGRES_PASSWORD=ci \
    "$postgres_image" -c cron.launch_active_jobs=off
  ready=false
  for attempt in {1..60}; do
    if docker exec -e PGPASSWORD=ci "$CONTRACT_DB_CONTAINER" psql -h 127.0.0.1 -U postgres -d ci -Atc \
      "SELECT 1 FROM pg_extension WHERE extname='pg_cron'" 2>/dev/null | grep -qx 1; then
      ready=true
      break
    fi
    sleep 1
  done
  [[ "$ready" == true ]]

  docker run -d --name "$stand_api" --network "$stand_name" --network-alias api -p 127.0.0.1::8080 \
    --add-host host.docker.internal:host-gateway -e SSL_CERT_FILE=/tmp/callback.pem \
    -v "$CONTRACT_CALLBACK_CERT:/tmp/callback.pem:ro" \
    -e SERVER_PORT=8080 -e DB_HOST=db -e DB_PORT=5432 \
    -e DB_NAME=ci -e DB_USER=postgres -e DB_PASSWORD=ci \
    -e WEBHOOK_ALLOW_PRIVATE_NETWORKS=true -e SMTP_HOST=127.0.0.1 -e SMTP_PORT=1025 -e SMTP_USER=ci \
    -e SMTP_PASS=ci -e SMTP_FROM=ci@example.invalid \
    -e API_URL=http://127.0.0.1:8080 -e PANEL_URL=http://localhost \
    -e WEBHOOK_SIGNING_KEY=ci-only-key-not-used-outside-tests \
    "$2"
  CONTRACT_API_URL="http://$(docker port "$stand_api" 8080/tcp)"
  export CONTRACT_API_URL
  ready=false
  for attempt in {1..60}; do
    if curl --fail --silent "$CONTRACT_API_URL/health" >/dev/null; then
      ready=true
      break
    fi
    sleep 1
  done
  [[ "$ready" == true ]]
}

seed_stand() {
  CONTRACT_API_KEY=$(openssl rand -hex 32)
  CONTRACT_PANEL_SESSION=$(openssl rand -hex 32)
  CONTRACT_DEVICE_TOKEN=$(openssl rand -hex 32)
  CONTRACT_DEVICE_ID=$(python3 -c 'import uuid; print(uuid.uuid4())')
  export CONTRACT_API_KEY CONTRACT_PANEL_SESSION CONTRACT_DEVICE_TOKEN CONTRACT_DEVICE_ID
  export CONTRACT_SESSION_COOKIE="session=$CONTRACT_PANEL_SESSION"
  export CONTRACT_CALLBACK_URL=https://host.docker.internal:18081/callback CONTRACT_CALLBACK_PORT=18081
  export CONTRACT_DB_CONTAINER
  docker exec -i "$CONTRACT_DB_CONTAINER" psql -U postgres -d ci -v ON_ERROR_STOP=1 \
    -v needs_device="$1" -v session="$CONTRACT_PANEL_SESSION" -v key="$CONTRACT_API_KEY" \
    -v device="$CONTRACT_DEVICE_ID" -v token="$CONTRACT_DEVICE_TOKEN" <<'SQL'
BEGIN;
INSERT INTO users(email) VALUES ('compatibility@example.test') RETURNING id AS account \gset
INSERT INTO sessions(user_id,token_hash,expires_at)
VALUES (:'account',encode(sha256(convert_to(:'session','UTF8')),'hex'),now()+interval '1 day');
INSERT INTO api_keys(user_id,name,key_hash)
VALUES (:'account','contract',encode(sha256(convert_to(:'key','UTF8')),'hex'));
\if :needs_device
INSERT INTO devices(id,user_id,short_id) VALUES (:'device',:'account','CONTRACT');
INSERT INTO device_sessions(device_id,user_id,token_hash)
VALUES (:'device',:'account',encode(sha256(convert_to(:'token','UTF8')),'hex'));
\endif
COMMIT;
SQL
}
