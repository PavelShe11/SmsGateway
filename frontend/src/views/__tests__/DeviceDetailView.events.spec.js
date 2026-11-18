import { describe, it, expect, vi, beforeEach } from 'vitest'
import { shallowMount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

const handlers = {}

vi.mock('vue-router', () => ({
  useRoute:  () => ({ params: { id: 'dev-1' } }),
  useRouter: () => ({ push: vi.fn() }),
}))
vi.mock('../../api/devices', () => ({
  getDevice:       vi.fn(() => Promise.resolve({ device_id: 'dev-1', is_online: true, queue: 0, queue_capacity: 30, backlog: 0, sim_list: [] })),
  reconnectDevice: vi.fn(),
}))
vi.mock('../../stores/devices', () => ({
  useDevicesStore: () => ({ devices: [], details: {}, updateDevice: vi.fn(), removeDevice: vi.fn(), fetchDevices: vi.fn() }),
}))
vi.mock('../../stores/sms', () => ({
  useSmsStore: () => ({ recentList: [], fetchRecent: vi.fn() }),
}))
vi.mock('../../composables/useToast', () => ({
  emitToast: vi.fn(),
}))
vi.mock('../../composables/useServerEvents', () => ({
  useServerEvents: () => ({
    on: (kind, fn) => { handlers[kind] = fn; return () => { delete handlers[kind] } },
    degraded: { value: false },
  }),
}))

import { getDevice } from '../../api/devices'
import DeviceDetailView from '../DeviceDetailView.vue'

describe('DeviceDetailView — push-обновления', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    getDevice.mockClear()
  })

  it('показывает доступность только в карточке батареи', async () => {
    const d = { device_id: 'dev-1', is_online: true, status: 'syncing', queue: 0, sim_list: [] }
    getDevice.mockResolvedValue(d)
    const wrapper = shallowMount(DeviceDetailView, { global: { stubs: { teleport: true } } })
    await flushPromises()
    expect(wrapper.text()).not.toMatch(/online|offline|синхронизация|готов/)
    getDevice.mockResolvedValue({ ...d, status: 'ready' })
    handlers.device()
    await flushPromises()
    expect(wrapper.text()).not.toMatch(/online|offline|синхронизация|готов/)
    getDevice.mockResolvedValue({ ...d, status: 'ready', is_online: false })
    handlers.device()
    await flushPromises()
    expect(wrapper.text()).not.toContain('online')
    expect(wrapper.text()).not.toContain('offline')
    expect(wrapper.findComponent({ name: 'KpiTile' }).props('sub')).toBe('offline')
    wrapper.unmount()
  })

  it('перечитывает устройство по событиям sms и device', async () => {
    shallowMount(DeviceDetailView, { global: { stubs: { teleport: true } } })
    await new Promise(r => setTimeout(r))
    getDevice.mockClear() // сбросить вызов из onMounted — интересует только реакция на события

    handlers['sms']()
    handlers['device']()
    await new Promise(r => setTimeout(r))

    expect(getDevice).toHaveBeenCalledTimes(2)
  })
})

describe('DeviceDetailView — прямое открытие', () => {
  it('монтирует заголовок и действия вместе с оболочкой и завершает загрузку', async () => {
    setActivePinia(createPinia())
    const host = document.createElement('div')
    document.body.append(host)
    let wrapper
    try {
      wrapper = shallowMount({
        components: { DeviceDetailView },
        template: '<div><div id="az-topbar-title"/><div id="az-topbar-extra"/><DeviceDetailView/></div>',
      }, {
        attachTo: host,
        global: { stubs: { DeviceDetailView: false, teleport: false } },
      })
      await flushPromises()
      expect(document.querySelector('#az-topbar-extra [aria-label="Обновить"]')).not.toBeNull()
      expect(wrapper.text()).not.toContain('// загрузка...')
      expect(document.querySelector('#az-topbar-title span')).not.toBeNull()
    } finally {
      wrapper?.unmount()
      host.remove()
    }
  })
})
