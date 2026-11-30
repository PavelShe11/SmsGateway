import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { shallowMount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))
vi.mock('../../api/devices', () => ({
  getDevices: vi.fn(),
  getDevicesPage: vi.fn(),
  editDevice: vi.fn(),
  unbindDevice: vi.fn(),
}))
vi.mock('../../composables/useToast', () => ({ emitToast: vi.fn() }))
vi.mock('../../composables/useServerEvents', async () => {
  const { ref } = await import('vue')
  return { useServerEvents: () => ({ on: () => () => {}, degraded: ref(false) }) }
})

import { getDevicesPage } from '../../api/devices'
import { useDevicesStore } from '../../stores/devices'
import DevicesView from '../DevicesView.vue'

// Локальное время: колонка форматирует дату в часовом поясе браузера.
const ts = Math.floor(new Date(2026, 9, 11, 15, 14).getTime() / 1000)
const device = (over) => ({
  device_id: 'dev-1', name: 'Pixel', short_id: 'AAAAAA', is_online: false, is_active: true,
  battery: 80, is_charging: false, queue: 0, sim_list: [], last_online_date: ts, ...over,
})

const page = (list, counts = {}) => ({
  list,
  pagination: { page: 1, page_size: 10, total: list.length },
  counts: { all: list.length, online: 0, offline: 0, active: 0, inactive: 0, ...counts },
})

async function render(devices) {
  getDevicesPage.mockResolvedValue(page(devices))
  const wrapper = shallowMount(DevicesView, { global: { stubs: { teleport: true } } })
  await flushPromises()
  return wrapper.text()
}

describe('DevicesView — колонка «Было в сети»', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    // Node 26 подменяет localStorage своим, без файла он нерабочий.
    vi.stubGlobal('localStorage', { getItem: () => null, setItem: () => {}, removeItem: () => {} })
    vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
  })

  it('online — «Сейчас», offline — дата и время', async () => {
    const text = await render([
      device({ device_id: 'on', is_online: true }),
      device({ device_id: 'off', is_online: false }),
    ])
    expect(text).toContain('БЫЛО В СЕТИ')
    expect(text).toContain('Сейчас')
    expect(text.match(/11\.10\.2026 15:14/g)).toHaveLength(1)
    expect(text).not.toMatch(/\bnow\b/)
  })

  it('показывает syncing и ready как online, offline имеет приоритет', async () => {
    const text = await render([
      device({ device_id: 'sync', is_online: true, status: 'syncing' }),
      device({ device_id: 'ready', is_online: true, status: 'ready' }),
      device({ device_id: 'off', is_online: false, status: 'ready' }),
    ])
    expect(text.match(/online/g)).toHaveLength(2)
    expect(text).not.toContain('синхронизация')
    expect(text).not.toContain('готов')
    expect(text).toContain('offline')
  })

  it('пишет «Никогда» для offline-устройства без даты', async () => {
    const text = await render([device({ last_online_date: null })])
    expect(text).toContain('Никогда')
    expect(text).not.toContain('never')
  })
})

describe('DevicesView — серверная пагинация', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.stubGlobal('localStorage', { getItem: () => null, setItem: () => {}, removeItem: () => {} })
    vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
    vi.useFakeTimers()
  })
  afterEach(() => vi.useRealTimers())

  it('запрашивает страницу с page/page_size/status/search, счётчики вкладок — из ответа', async () => {
    getDevicesPage.mockResolvedValue(page([device({})], { online: 7, offline: 3, active: 9, inactive: 1 }))
    const wrapper = shallowMount(DevicesView, { global: { stubs: { teleport: true } } })
    await flushPromises()
    expect(getDevicesPage).toHaveBeenLastCalledWith({ page: 1, page_size: 10, status: 'all' }, expect.anything())
    expect(wrapper.findComponent({ name: 'TabStrip' }).props('tabs').map(t => t.count)).toEqual([1, 7, 3, 9, 1])

    const store = useDevicesStore()
    store.query.status = 'online'
    store.query.search = 'pix'
    await flushPromises()
    expect(getDevicesPage).toHaveBeenLastCalledWith({ page: 1, page_size: 10, status: 'online', search: 'pix' }, expect.anything())
  })
})
