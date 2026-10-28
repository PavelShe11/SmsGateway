import { describe, it, expect, vi, beforeEach } from 'vitest'
import { shallowMount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

// Обвязка повторяет DeviceDetailView.capacity.spec.js: vi.mock хойстится в файл спека,
// поэтому вынести её в общий модуль нельзя — фабрики моков обязаны жить здесь.
vi.mock('vue-router', () => ({
  useRoute:  () => ({ params: { id: 'dev-1' } }),
  useRouter: () => ({ push: vi.fn() }),
}))
vi.mock('../../api/devices', () => ({
  getDevice:       vi.fn(),
  reconnectDevice: vi.fn(() => Promise.resolve()),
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
  useServerEvents: () => ({ on: () => () => {}, degraded: { value: false } }),
}))

import { getDevice, reconnectDevice } from '../../api/devices'
import DeviceDetailView from '../DeviceDetailView.vue'

async function mountDeviceDetail(overrides = {}) {
  getDevice.mockResolvedValue({
    device_id: 'dev-1', is_online: true, queue: 0, queue_capacity: 30, backlog: 0, sim_list: [],
    ...overrides,
  })
  const wrapper = shallowMount(DeviceDetailView, { global: { stubs: { teleport: true } } })
  await new Promise(r => setTimeout(r))
  return wrapper
}

describe('DeviceDetailView — переподключение', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
  })

  it('подтверждение диалога дёргает reconnectDevice', async () => {
    const wrapper = await mountDeviceDetail()

    await wrapper.find('[data-test="reconnect"]').trigger('click')
    await wrapper.findComponent('[data-test="reconnect-confirm"]').vm.$emit('confirm')

    expect(reconnectDevice).toHaveBeenCalledWith('dev-1')
  })

  // Кнопка выключена у офлайн-устройства: команда всё равно некуда доедет.
  it('офлайн-устройству кнопка недоступна', async () => {
    const wrapper = await mountDeviceDetail({ is_online: false })

    expect(wrapper.find('[data-test="reconnect"]').attributes('disabled')).toBeDefined()
  })
})
