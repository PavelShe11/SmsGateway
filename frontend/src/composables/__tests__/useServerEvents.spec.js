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
