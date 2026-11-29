#!/usr/bin/env bash
set -euo pipefail
source scripts/contract-stand.sh
client=$1
postgres=$2
image=$3
actor=$4
trap cleanup EXIT
start_stand "$postgres" "$image"
if [[ "$actor" == SmsAgent ]]; then seed_stand true; else seed_stand false; fi
case "$actor" in
  SmsAgent)
    cd "$client/mobile-kmp"
    ./gradlew --no-daemon :app:testDebugUnitTest --tests '*LiveContractTest' ;;
  Panel)
    cd "$client/frontend"
    npm ci
    npm run build
    npx playwright install --with-deps chromium
    cat > "$RUNNER_TEMP/panel.conf" <<'NGINX'
server {
  listen 4173;
  root /usr/share/nginx/html;
  location /api/ {
    proxy_pass http://api:8080/;
    proxy_buffering off;
    proxy_http_version 1.1;
  }
  location / { try_files $uri $uri/ /index.html; }
}
NGINX
    docker run -d --name "$stand_panel" --network "$stand_name" -p 127.0.0.1::4173 \
      -v "$PWD/dist:/usr/share/nginx/html:ro" \
      -v "$RUNNER_TEMP/panel.conf:/etc/nginx/conf.d/default.conf:ro" nginx:alpine
    export CONTRACT_PANEL_ORIGIN="http://$(docker port "$stand_panel" 4173/tcp)"
    curl --retry 20 --retry-connrefused --retry-delay 1 --fail "$CONTRACT_PANEL_ORIGIN/"
    npx playwright test --config=e2e/playwright.config.js ;;
  External)
    cd "$client"
    status=0
    python3 -m unittest contracts.public.test_sms || status=1
    python3 -m unittest contracts.webhook.test_delivery || status=1
    exit "$status" ;;
  *) echo "Unknown actor: $actor" >&2; exit 2 ;;
esac
