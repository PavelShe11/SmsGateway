import { ref } from 'vue'
import { openEventStream } from '../api/events'

// Состояние модульное, а не на инстанс composable: одно соединение на вкладку,
// разделяемое всеми подписчиками. По EventSource на компонент свело бы на нет
// весь смысл единого канала и упёрлось бы в браузерный лимит соединений.
// Пауза перед повторным открытием после окончательного закрытия потока: растёт вдвое
// до потолка, чтобы лежащий backend не получал шквал запросов.
const REOPEN_MIN = 1000
const REOPEN_MAX = 30000

let source = null
let openTimer = null
let reopenTimer = null
let reopenDelay = REOPEN_MIN
let everOpened = false
let refCount = 0

const handlers = new Map() // kind -> Set<fn>
const resyncHandlers = new Set()

// degraded — streaming в этой среде не проходит (например, прокси режет
// text/event-stream). На этот флаг опирается fallback на часы.
export const degraded = ref(false)

// Столько ждём первый кадр. Сервер шлёт ": connected" сразу при подключении,
// так что 10 секунд — это заведомо не «сервер думает», а «streaming не доходит».
const OPEN_TIMEOUT = 10000

function attach(kind) {
  source.addEventListener(kind, (e) => {
    for (const fn of handlers.get(kind) || []) fn(e.data)
  })
}

// Соединение открылось повторно: за разрыв могли пропасть события. Виды без состояния
// просто перечитываются; bound:* — разовое событие с данными, его восполняет onResync.
function resync() {
  for (const [kind, set] of handlers) {
    if (kind.startsWith('bound:')) continue
    for (const fn of set) fn('{}')
  }
  for (const fn of resyncHandlers) fn()
}

function scheduleReopen() {
  if (reopenTimer || refCount === 0) return
  reopenTimer = setTimeout(() => {
    reopenTimer = null
    source = null
    ensureOpen()
  }, reopenDelay)
  reopenDelay = Math.min(reopenDelay * 2, REOPEN_MAX)
}

function ensureOpen() {
  if (source) return

  source = openEventStream()
  openTimer = setTimeout(() => { degraded.value = true }, OPEN_TIMEOUT)

  source.onopen = () => {
    clearTimeout(openTimer)
    openTimer = null
    degraded.value = false
    reopenDelay = REOPEN_MIN
    // Любое открытие, кроме самого первого: автопереподключение браузера или наше.
    if (everOpened) resync()
    everOpened = true
  }

  // Обрыв сети EventSource переживает сам (CONNECTING, затем onopen). Окончательно
  // закрытое соединение (ответ не-200) браузер не восстановит — открываем заново сами.
  source.onerror = () => {
    if (source && source.readyState === EventSource.CLOSED) {
      degraded.value = true
      scheduleReopen()
    }
  }

  for (const kind of handlers.keys()) attach(kind)
}

export function closeEventStream() {
  if (openTimer) { clearTimeout(openTimer); openTimer = null }
  if (reopenTimer) { clearTimeout(reopenTimer); reopenTimer = null }
  if (source) { source.close(); source = null }
  handlers.clear()
  resyncHandlers.clear()
  refCount = 0
  reopenDelay = REOPEN_MIN
  everOpened = false
  degraded.value = false
}

export function useServerEvents() {
  // on возвращает функцию отписки — её и зовут из onUnmounted.
  function on(kind, fn) {
    if (!handlers.has(kind)) {
      handlers.set(kind, new Set())
      if (source) attach(kind)
    }
    handlers.get(kind).add(fn)
    refCount++
    ensureOpen()

    return () => {
      // delete вернёт false, если closeEventStream (signOut) уже очистил подписки:
      // иначе счётчик ушёл бы в минус.
      // Последний подписчик ушёл — соединение держать не за кем.
      if (handlers.get(kind)?.delete(fn) && --refCount === 0) closeEventStream()
    }
  }

  // onResync — для подписчиков с состоянием (диалог привязки): зовётся после каждого
  // повторного открытия потока. Возвращает функцию отписки.
  function onResync(fn) {
    resyncHandlers.add(fn)
    return () => resyncHandlers.delete(fn)
  }

  return { on, onResync, degraded }
}
