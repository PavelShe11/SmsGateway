import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { mount } from '@vue/test-utils'

const subs = new Map()
const degraded = ref(false)
const emit = kind => (subs.get(kind) || []).slice().forEach(fn => fn('{}'))
vi.mock('../useServerEvents', () => ({
  useServerEvents: () => ({
    degraded,
    on: (kind, fn) => {
      if (!subs.has(kind)) subs.set(kind, [])
      subs.get(kind).push(fn)
      return () => subs.set(kind, subs.get(kind).filter(f => f !== fn))
    },
  }),
}))

let mod
const wrap = (setup) => mount(defineComponent({ setup, render: () => h('div') }))
const hidden = (v) => Object.defineProperty(document, 'hidden', { value: v, configurable: true })

// Экран SMS; данные уже есть, load — шпион.
function screen(load) {
  return wrap(() => mod.useScreenData({ key: 'sms', kinds: ['sms'], load, hasData: () => true }))
}

beforeEach(async () => {
  vi.resetModules() // changedAt/loadedAt модульные — каждому тесту чистые
  subs.clear()
  degraded.value = false
  hidden(false)
  vi.useFakeTimers()
  mod = await import('../useScreenData')
})
afterEach(() => { vi.useRealTimers(); hidden(false) })

describe('useScreenData', () => {
  it('событие своего вида перечитывает тихо, чужого — нет', async () => {
    const load = vi.fn().mockResolvedValue(undefined)
    const w = screen(load)
    load.mockClear() // первая загрузка при открытии не интересует
    emit('device')
    expect(load).not.toHaveBeenCalled()
    emit('sms')
    expect(load).toHaveBeenCalledWith({ silent: true })
    w.unmount()
  })

  it('возврат на экран: без изменений запроса нет, с изменением позже loadedAt — один запрос', async () => {
    const load = vi.fn().mockResolvedValue(undefined)
    const shell = wrap(() => mod.useChangeTracking())
    screen(load).unmount() // загрузка при открытии, loadedAt поставлен
    await vi.advanceTimersByTimeAsync(10)
    load.mockClear()

    screen(load).unmount()
    expect(load).not.toHaveBeenCalled()

    emit('sms') // экрана нет на виду, трекер отмечает
    screen(load)
    expect(load).toHaveBeenCalledTimes(1)
    shell.unmount()
  })

  it('degraded: запрос при каждом открытии', async () => {
    const load = vi.fn().mockResolvedValue(undefined)
    screen(load).unmount()
    await vi.advanceTimersByTimeAsync(10)
    load.mockClear()
    degraded.value = true
    screen(load).unmount()
    expect(load).toHaveBeenCalledTimes(1)
  })

  it('скрытая вкладка не грузит, при возврате грузит, если были изменения', async () => {
    const load = vi.fn().mockResolvedValue(undefined)
    const shell = wrap(() => mod.useChangeTracking())
    const w = screen(load)
    await vi.advanceTimersByTimeAsync(10)
    load.mockClear()

    hidden(true)
    await vi.advanceTimersByTimeAsync(10)
    emit('sms')
    expect(load).not.toHaveBeenCalled()

    hidden(false)
    document.dispatchEvent(new Event('visibilitychange'))
    expect(load).toHaveBeenCalledTimes(1)
    w.unmount()
    shell.unmount()
  })
})
