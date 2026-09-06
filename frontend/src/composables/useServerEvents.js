import { ref } from 'vue'
import { openEventStream } from '../api/events'

// Состояние модульное, а не на инстанс composable: одно соединение на вкладку,
// разделяемое всеми подписчиками. По EventSource на компонент свело бы на нет
// весь смысл единого канала и упёрлось бы в браузерный лимит соединений.
let source = null
let openTimer = null
let refCount = 0

const handlers = new Map() // kind -> Set<fn>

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

function ensureOpen() {
  if (source) return

  source = openEventStream()
  openTimer = setTimeout(() => { degraded.value = true }, OPEN_TIMEOUT)

  source.onopen = () => {
    clearTimeout(openTimer)
    openTimer = null
    degraded.value = false
  }

  // Переподключение EventSource делает сам; onerror нужен только чтобы поймать
  // окончательно закрытое соединение — при нём браузер уже не переподключится.
  source.onerror = () => {
    if (source && source.readyState === EventSource.CLOSED) degraded.value = true
  }

  for (const kind of handlers.keys()) attach(kind)
}

export function closeEventStream() {
  if (openTimer) { clearTimeout(openTimer); openTimer = null }
  if (source) { source.close(); source = null }
  handlers.clear()
  refCount = 0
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
      handlers.get(kind)?.delete(fn)
      // Последний подписчик ушёл — соединение держать не за кем.
      if (--refCount === 0) closeEventStream()
    }
  }

  return { on, degraded }
}
