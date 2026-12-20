# Подключается из run.sh. До подготовки БД дожидаемся первого снимка.
METRICS_PID=
KILL_PID=
cleanup() {
  local rc=$?
  if [ -n "$KILL_PID" ]; then kill "$KILL_PID" 2>/dev/null || true; fi
  if [ -n "$METRICS_PID" ]; then
    touch "$OUT/host.stop"
    if ! wait "$METRICS_PID"; then
      echo "Ошибка сборщика, см. $OUT/host.log" >&2
      if [ "$rc" = 0 ]; then rc=1; fi
    fi
    rm -f "$OUT/host.stop"
  fi
  exit "$rc"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

start_metrics() {
  if [ "${LT_HOST_METRICS:-1}" = 0 ]; then return; fi
  local python=perf/results/metrics-env/bin/python
  if [ -x perf/results/metrics-env/Scripts/python.exe ]; then
    python=perf/results/metrics-env/Scripts/python.exe
  elif [ ! -x "$python" ]; then
    python=python3
  fi
  "$python" -c 'import psutil' || {
    echo 'Установите psutil по perf/host-metrics.md или задайте LT_HOST_METRICS=0' >&2
    exit 1
  }
  local args=(--run-dir "$OUT")
  if [ "$(uname -s)" = Darwin ] && [ "${LT_POWERMETRICS:-1}" != 0 ]; then
    if [ -t 0 ] && /usr/bin/sudo -v; then
      args+=(--powermetrics)
    else
      echo 'Нет авторизации sudo. Сбор метрик без powermetrics.' >&2
    fi
  fi
  "$python" -B perf/host_metrics.py "${args[@]}" > "$OUT/host.log" 2>&1 &
  METRICS_PID=$!
  local i
  for ((i=0; i<100; i++)); do
    if [ -f "$OUT/host.ready" ]; then
      echo "Сбор метрик запущен: $OUT/host.prom.gz"
      return
    fi
    kill -0 "$METRICS_PID" 2>/dev/null || break
    sleep 0.1
  done
  cat "$OUT/host.log" >&2
  echo 'Не получен первый снимок метрик' >&2
  exit 1
}
