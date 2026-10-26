import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'

vi.mock('../../api/events', () => ({
  openEventStream: vi.fn(),
}))

import { openEventStream } from '../../api/events'
import { useServerEvents, closeEventStream, degraded } from '../useServerEvents'

class FakeEventSource {
  constructor() {
    this.listeners = {}
    this.readyState = 0
    FakeEventSource.instances.push(this)
  }
  addEventListener(kind, fn) {
    (this.listeners[kind] ||= []).push(fn)
  }
  emit(kind, data = '{}') {
    for (const fn of this.listeners[kind] || []) fn({ data })
  }
  close() { this.readyState = FakeEventSource.CLOSED }
}
FakeEventSource.CLOSED = 2
FakeEventSource.instances = []

beforeEach(() => {
  FakeEventSource.instances = []
  openEventStream.mockImplementation(() => new FakeEventSource())
  closeEventStream()
})

afterEach(() => {
  closeEventStream()
})

describe('useServerEvents', () => {
  it('одно соединение на несколько подписчиков', () => {
    const { on } = useServerEvents()
    on('sms', () => {})
    on('device', () => {})

    expect(openEventStream).toHaveBeenCalledTimes(1)
  })

  it('доставляет событие своего вида подписчику', () => {
    const { on } = useServerEvents()
    const handler = vi.fn()
    on('sms', handler)

    FakeEventSource.instances[0].emit('sms')

    expect(handler).toHaveBeenCalledTimes(1)
  })

  it('закрывает соединение, когда отписался последний подписчик', () => {
    const { on } = useServerEvents()
    const off = on('sms', () => {})

    off()

    expect(FakeEventSource.instances[0].readyState).toBe(FakeEventSource.CLOSED)
  })

  it('помечает degraded, если onopen не пришёл за 10 секунд', () => {
    vi.useFakeTimers()
    const { on } = useServerEvents()
    on('sms', () => {})

    vi.advanceTimersByTime(10000)

    expect(degraded.value).toBe(true)
    vi.useRealTimers()
  })

  it('передаёт data кадра в обработчик', () => {
    const { on } = useServerEvents()
    const handler = vi.fn()
    on('bound:abc', handler)

    FakeEventSource.instances[0].emit('bound:abc', '{"deviceId":"xyz"}')

    expect(handler).toHaveBeenCalledWith('{"deviceId":"xyz"}')
  })
})

describe('useServerEvents — переоткрытие и resync', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.stubGlobal('EventSource', { CLOSED: 2 })
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  const closeByServer = (es) => { es.readyState = FakeEventSource.CLOSED; es.onerror() }

  it('не перечитывает данные при первом открытии', () => {
    const { on } = useServerEvents()
    const handler = vi.fn()
    on('sms', handler)

    FakeEventSource.instances[0].onopen()

    expect(handler).not.toHaveBeenCalled()
  })

  it('после повторного onopen зовёт обработчики видов, но не bound:*', () => {
    const { on } = useServerEvents()
    const sms = vi.fn()
    const bound = vi.fn()
    on('sms', sms)
    on('bound:abc', bound)
    const es = FakeEventSource.instances[0]

    es.onopen()
    es.onopen() // автопереподключение браузера

    expect(sms).toHaveBeenCalledWith('{}')
    expect(bound).not.toHaveBeenCalled()
  })

  it('onResync вызывается после повторного открытия, но не первого', () => {
    const { on, onResync } = useServerEvents()
    const resync = vi.fn()
    on('sms', () => {})
    onResync(resync)
    const es = FakeEventSource.instances[0]

    es.onopen()
    expect(resync).not.toHaveBeenCalled()
    es.onopen()

    expect(resync).toHaveBeenCalledTimes(1)
  })

  it('переоткрывает закрытый поток с растущей паузой', () => {
    const { on } = useServerEvents()
    on('sms', () => {})

    closeByServer(FakeEventSource.instances[0])
    vi.advanceTimersByTime(999)
    expect(FakeEventSource.instances).toHaveLength(1)
    vi.advanceTimersByTime(1)
    expect(FakeEventSource.instances).toHaveLength(2)

    closeByServer(FakeEventSource.instances[1])
    vi.advanceTimersByTime(1999)
    expect(FakeEventSource.instances).toHaveLength(2)
    vi.advanceTimersByTime(1)
    expect(FakeEventSource.instances).toHaveLength(3)
  })

  it('переоткрытый поток доставляет события и делает resync', () => {
    const { on } = useServerEvents()
    const handler = vi.fn()
    on('sms', handler)
    FakeEventSource.instances[0].onopen()
    closeByServer(FakeEventSource.instances[0])
    vi.advanceTimersByTime(1000)
    const reopened = FakeEventSource.instances[1]

    reopened.onopen()
    expect(handler).toHaveBeenCalledTimes(1) // resync
    reopened.emit('sms')

    expect(handler).toHaveBeenCalledTimes(2)
  })

  it('не переоткрывает поток, если подписчиков не осталось', () => {
    const { on } = useServerEvents()
    const off = on('sms', () => {})
    closeByServer(FakeEventSource.instances[0])

    off()
    vi.advanceTimersByTime(60000)

    expect(FakeEventSource.instances).toHaveLength(1)
  })

  it('отписка после closeEventStream не уводит счётчик подписчиков в минус', () => {
    const { on } = useServerEvents()
    const offStale = on('sms', () => {})
    closeEventStream() // signOut
    offStale()

    const off = on('sms', () => {})
    off()

    expect(FakeEventSource.instances[1].readyState).toBe(FakeEventSource.CLOSED)
  })
})
