#!/usr/bin/env bash
# Проверяет жизненный цикл без запуска Docker, k6 и восстановления БД.
set -euo pipefail
cd "$(dirname "$0")/.."
export LT_POWERMETRICS=0
for rc in 0 7 130; do
  OUT=$(mktemp -d)
  actual=0
  bash -euc '
    OUT=$1
    . perf/monitor.sh
    start_metrics
    test -s "$OUT/host.prom.gz"
    if [ "$2" = 130 ]; then kill -INT $$; fi
    exit "$2"
  ' bash "$OUT" "$rc" || actual=$?
  test "$actual" = "$rc"
  gzip -t "$OUT/host.prom.gz"
  test ! -f "$OUT/host.ready"
  test ! -f "$OUT/host.stop"
  echo "OK exit=$rc"
  rm -f "$OUT/host.prom.gz" "$OUT/host.log"
  rmdir "$OUT"
done
