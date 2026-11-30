import { describe, it, expect, vi, afterEach } from 'vitest'
import { shallowMount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('vue-router', () => ({
  useRoute:  () => ({ params: { id: 'dev-1' } }),
  useRouter: () => ({ push: vi.fn() }),
}))
vi.mock('../../api/devices', () => ({
  getDevice:       vi.fn(() => Promise.resolve({ device_id: 'dev-1', is_online: true, queue: 0, queue_capacity: 30, backlog: 0, sim_list: [] })),
  reconnectDevice: vi.fn(),
}))
vi.mock('../../api/user', () => ({
  getUserSettings: vi.fn(() => Promise.resolve({ data: { balancer_strategy: 'random' } })),
}))
vi.mock('../../stores/devices', () => ({
  useDevicesStore: () => ({ devices: [], details: {}, updateDevice: vi.fn(), removeDevice: vi.fn(), fetchDevices: vi.fn() }),
}))
vi.mock('../../stores/sms', () => ({
  useSmsStore: () => ({
    recentList: Array.from({ length: 5 }, (_, i) => ({
      id: i + 1, requested_device_id: 'dev-1', device_took_id: 'dev-1', direction: 'outgoing',
      status: 'sent', created_at: 1700000000 + i, correspondent_phone_number: '+79210000000', message: 'x',
    })),
    fetchRecent: vi.fn(),
  }),
}))
vi.mock('../../composables/useToast', () => ({ emitToast: vi.fn() }))
vi.mock('../../composables/useServerEvents', () => ({
  useServerEvents: () => ({ on: () => () => {}, degraded: { value: false } }),
}))
// Замер, как у useFitRows в блоке, который растёт вместе со строками: после каждой перерисовки
// высота строки выходит другой. Если таблица читает замер, перерисовка запускает новый замер.
vi.mock('../../composables/useFitRows', async () => {
  const { reactive, onUpdated } = await import('vue')
  return {
    useFitRows: () => {
      const fit = reactive({ count: 10, rowH: 40, fills: true, full: n => n >= fit.count && fit.fills })
      onUpdated(() => { fit.rowH = fit.rowH === 40 ? 41 : 40 })
      return fit
    },
  }
})

import DeviceDetailView from '../DeviceDetailView.vue'

describe('DeviceDetailView — последние сообщения', () => {
  afterEach(() => vi.restoreAllMocks())

  it('меньше 10 сообщений: высота строк не зависит от замера, перерисовка не зацикливается', async () => {
    setActivePinia(createPinia())
    const logged = []
    vi.spyOn(console, 'warn').mockImplementation((...a) => logged.push(a.join(' ')))
    vi.spyOn(console, 'error').mockImplementation((...a) => logged.push(a.join(' ')))

    const w = shallowMount(DeviceDetailView, { global: { stubs: { teleport: true } } })
    await flushPromises()

    const table = w.find('table.az-fit')
    expect(table.exists()).toBe(true)
    expect(table.element.style.getPropertyValue('--row-h')).toBe('36px')
    expect(table.classes()).not.toContain('az-full')
    expect(logged.filter(m => m.includes('Maximum recursive updates'))).toEqual([])
  })
})
