import { onMounted, onUnmounted, watch } from 'vue'
import { useServerEvents } from './useServerEvents'

// Свежесть данных экранов.
// changedAt[вид] — когда данные этого вида последний раз менялись: пришло SSE-событие или поток
// переоткрылся (события за разрыв потеряны — useServerEvents.resync зовёт обработчики всех видов).
// loadedAt[экран] — когда началась последняя удачная загрузка экрана. Время старта, а не ответа:
// изменение, пришедшее во время запроса, могло в ответ не попасть.
const KINDS = ['sms', 'device', 'api_key', 'webhook']
const changedAt = {}
const loadedAt = {}

// useChangeTracking — один раз на панель, в setup оболочки (AppLayout), до экранов. Отмечает
// изменения всех видов, даже тех, чьих экранов сейчас нет на виду: EventSource доставляет событие
// только подписанным видам, и без трекера экран при возврате не узнал бы, что устарел.
export function useChangeTracking() {
  const { on } = useServerEvents()
  const offs = KINDS.map(kind => on(kind, () => { changedAt[kind] = Date.now() }))
  onUnmounted(() => offs.forEach(off => off()))
}

// useScreenData — загрузка данных экрана по правилам свежести:
// - экран на виду перечитывается по событиям своих видов — на месте, без скелетона;
// - при открытии экрана запрос идёт, только если данных нет, по его видам было изменение позже
//   его загрузки или поток событий недоступен (о изменениях тогда не узнать);
// - экран не на виду (active() ложно или вкладка браузера скрыта) ничего не грузит: изменения
//   копятся в changedAt, перечитывание — при возврате.
// key — ключ экрана (строка или функция, если зависит от маршрута); kinds — виды событий экрана;
// load({ silent }) — загрузка, silent: данные уже есть, скелетон не нужен; вернуть false, если не
// удалась, иначе экран будет считаться свежим; hasData() — есть ли что показать.
export function useScreenData({ key, kinds, load, hasData, active = () => true }) {
  const { on, degraded } = useServerEvents()
  const keyOf = typeof key === 'function' ? key : () => key

  const visible = () => active() && !document.hidden
  const stale = () => !hasData() || degraded.value
    || kinds.some(kind => (changedAt[kind] ?? 0) > (loadedAt[keyOf()] ?? 0))

  async function run() {
    const k = keyOf()
    const started = Date.now()
    try {
      if ((await load({ silent: hasData() })) !== false) loadedAt[k] = started
    } catch {
      // загрузка не отмечена — экран перечитается при следующем поводе
    }
  }

  function refreshIfStale() {
    if (visible() && stale()) run()
  }

  let offs = []
  onMounted(() => {
    offs = kinds.map(kind => on(kind, () => { if (visible()) run() }))
    document.addEventListener('visibilitychange', refreshIfStale)
    refreshIfStale()
  })
  onUnmounted(() => {
    offs.forEach(off => off())
    document.removeEventListener('visibilitychange', refreshIfStale)
  })
  watch([active, keyOf], refreshIfStale)
}
