import { describe, it, expect, vi, beforeEach } from 'vitest'
import { shallowMount } from '@vue/test-utils'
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
