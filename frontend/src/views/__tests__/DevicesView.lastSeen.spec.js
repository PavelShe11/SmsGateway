import { describe, it, expect, vi, beforeEach } from 'vitest'
import { shallowMount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))
vi.mock('../../api/devices', () => ({
  getDevices: vi.fn(),
  editDevice: vi.fn(),
  unbindDevice: vi.fn(),
}))
vi.mock('../../composables/useToast', () => ({ emitToast: vi.fn() }))
vi.mock('../../composables/useServerEvents', async () => {
  const { ref } = await import('vue')
  return { useServerEvents: () => ({ on: () => () => {}, degraded: ref(false) }) }
})

import { getDevices } from '../../api/devices'
import DevicesView from '../DevicesView.vue'

// Локальное время: колонка форматирует дату в часовом поясе браузера.
const ts = Math.floor(new Date(2026, 9, 11, 15, 14).getTime() / 1000)
const device = (over) => ({
  device_id: 'dev-1', name: 'Pixel', short_id: 'AAAAAA', is_online: false, is_active: true,
  battery: 80, is_charging: false, queue: 0, sim_list: [], last_online_date: ts, ...over,
})

async function render(devices) {
  getDevices.mockResolvedValue(devices)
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

  it('пишет «Никогда» для offline-устройства без даты', async () => {
    const text = await render([device({ last_online_date: null })])
    expect(text).toContain('Никогда')
    expect(text).not.toContain('never')
  })
})
