import { describe, it, expect, vi, beforeEach } from 'vitest'
import { shallowMount } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

// Node 26 объявляет собственный глобальный localStorage (недоступный без --localstorage-file)
// и он перекрывает jsdom-овский — подставляем минимальную реализацию вручную.
Object.defineProperty(globalThis, 'localStorage', {
  configurable: true,
  value: (() => {
    const m = new Map()
    return {
      getItem:    (k) => (m.has(k) ? m.get(k) : null),
      setItem:    (k, v) => m.set(k, String(v)),
      removeItem: (k) => m.delete(k),
      clear:      () => m.clear(),
    }
  })(),
})

const updateDevice = vi.fn()
const toasts = []

vi.mock('vue-router', () => ({
  useRoute:  () => ({ params: { id: 'dev-1' } }),
  useRouter: () => ({ push: vi.fn() }),
}))
vi.mock('../../api/devices', () => ({
  getDevice:     vi.fn(() => Promise.resolve({ device_id: 'dev-1', queue: 3, queue_capacity: 30, backlog: 5, sim_list: [] })),
  reconnectDevice: vi.fn(),
}))
vi.mock('../../stores/devices', () => ({
  useDevicesStore: () => ({ devices: [], details: {}, updateDevice, removeDevice: vi.fn(), fetchDevices: vi.fn() }),
}))
vi.mock('../../stores/sms', () => ({
  useSmsStore: () => ({ recentList: [], fetchRecent: vi.fn() }),
}))
vi.mock('../../composables/useToast', () => ({
  emitToast: (t) => toasts.push(t),
}))
vi.mock('../../composables/useServerEvents', () => ({
  useServerEvents: () => ({ on: () => () => {}, degraded: { value: false } }),
}))

import { getDevice } from '../../api/devices'
import DeviceDetailView from '../DeviceDetailView.vue'

function mountView() {
  return shallowMount(DeviceDetailView, {
    global: { stubs: { teleport: true } },
  })
}

describe('DeviceDetailView — ёмкость очереди', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    updateDevice.mockReset()
    updateDevice.mockResolvedValue(undefined)
    toasts.length = 0
  })

  it('показывает значение с сервера, а не из localStorage', async () => {
    const view = mountView()
    await new Promise(r => setTimeout(r))
    expect(view.vm.queueCapacity).toBe(30)
    // Настройка общая для всех клиентов: localStorage тут быть не должно.
    expect(localStorage.getItem('device.queue_cap.dev-1')).toBeNull()
  })

  it('сохраняет значение в границах', async () => {
    const view = mountView()
    await new Promise(r => setTimeout(r))

    view.vm.onQueueCapInput('50')
    await view.vm.commitQueueCap()

    expect(updateDevice).toHaveBeenCalledWith('dev-1', { queue_capacity: 50 })
  })

  it.each([0, -1, 201])('не сохраняет значение вне границ: %i', async (value) => {
    const view = mountView()
    await new Promise(r => setTimeout(r))

    view.vm.onQueueCapInput(String(value))
    await view.vm.commitQueueCap()

    expect(updateDevice).not.toHaveBeenCalled()
    expect(toasts.at(-1)?.kind).toBe('error')
  })

  it('не шлёт запрос, если значение не изменилось', async () => {
    const view = mountView()
    await new Promise(r => setTimeout(r))

    view.vm.onQueueCapInput('30')
    await view.vm.commitQueueCap()

    expect(updateDevice).not.toHaveBeenCalled()
  })

  it('возвращает серверное значение, если запрос упал', async () => {
    updateDevice.mockRejectedValue(new Error('network'))
    const view = mountView()
    await new Promise(r => setTimeout(r))

    view.vm.onQueueCapInput('50')
    await view.vm.commitQueueCap()

    // Черновик сброшен, computed снова читает d.queue_capacity — экран не врёт
    // про значение, которое на сервер не доехало.
    expect(view.vm.queueCapacity).toBe(30)
    expect(toasts.at(-1)?.kind).toBe('error')
  })
})

describe('DeviceDetailView — бэклог (адресовано, но не назначено)', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    toasts.length = 0
  })

  // Queue ("занято") упирается в ёмкость по построению — гейт не назначит больше. Без
  // отдельного числа пользователь, отправивший 10 SMS телефону с ёмкостью 5, видел бы
  // только "5/5" и не понимал бы, что вторая пятёрка не потеряна, а ждёт очереди.
  it('показывает адресованные, но не назначенные SMS добавкой к занятому месту', async () => {
    const view = mountView()
    await new Promise(r => setTimeout(r))
    expect(view.text()).toContain('3 + 5 /')
  })

  it('не показывает добавку, если назначать больше нечего', async () => {
    getDevice.mockResolvedValueOnce({ device_id: 'dev-1', queue: 3, queue_capacity: 30, backlog: 0, sim_list: [] })
    const view = mountView()
    await new Promise(r => setTimeout(r))
    expect(view.text()).toContain('3 /')
    expect(view.text()).not.toContain('+')
  })
})
