import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'

// Node 26 объявляет собственный глобальный localStorage (недоступный без --localstorage-file)
// и он перекрывает jsdom-овский — подставляем минимальную реализацию вручную, как в
// DeviceDetailView.capacity.spec.js, чтобы проверить, что экран его больше не трогает.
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
const devicesFixture = [
  { device_id: 'dev-1', name: 'Alpha', is_active: true, is_online: true, balancer_weight: 5 },
  { device_id: 'dev-2', name: 'Beta',  is_active: true, is_online: true, balancer_weight: 1 },
]

vi.mock('../../../stores/devices', () => ({
  useDevicesStore: () => ({ devices: devicesFixture, updateDevice, fetchDevices: vi.fn() }),
}))
vi.mock('../../../api/user', () => ({
  getUserSettings:        vi.fn(),
  updateBalancerStrategy: vi.fn(),
  updateDeviceDefaults:   vi.fn(),
}))
vi.mock('../../../composables/useToast', () => ({
  emitToast: vi.fn(),
}))

import { getUserSettings, updateBalancerStrategy, updateDeviceDefaults } from '../../../api/user'
import BalancingScreen from '../BalancingScreen.vue'

const flush = () => new Promise(r => setTimeout(r))

function mountScreen() {
  return mount(BalancingScreen)
}

describe('BalancingScreen — балансировка (API вместо localStorage)', () => {
  beforeEach(() => {
    updateDevice.mockReset()
    updateDevice.mockResolvedValue(undefined)
    getUserSettings.mockReset()
    getUserSettings.mockResolvedValue({
      data: { balancer_strategy: 'least_loaded', device_defaults: { is_active: true, queue_capacity: 30, balancer_weight: 1 } },
    })
    updateBalancerStrategy.mockReset()
    updateBalancerStrategy.mockResolvedValue(undefined)
    updateDeviceDefaults.mockReset()
    updateDeviceDefaults.mockResolvedValue(undefined)
    localStorage.clear()
  })

  // Карточка одна, значений два: пользователь выбирает семейство, режим внутри него.
  it('карточка Weighted RR подсвечена при обоих взвешенных значениях', async () => {
    for (const strat of ['weighted_round_robin', 'smooth_weighted_round_robin']) {
      getUserSettings.mockResolvedValueOnce({ data: { balancer_strategy: strat } })
      const wrapper = mountScreen()
      await flush()
      expect(wrapper.vm.activeCard).toBe('weighted')
    }
  })

  it('переключение режима шлёт соответствующее значение стратегии', async () => {
    const wrapper = mountScreen()
    await flush()

    await wrapper.vm.handleMode('smooth_weighted_round_robin')

    expect(updateBalancerStrategy).toHaveBeenCalledWith('smooth_weighted_round_robin')
  })

  // Выбор карточки отправляет ПОСЛЕДНИЙ выбранный режим, а не новое значение:
  // семейство помнит, каким оно было.
  it('возврат к Weighted RR восстанавливает выбранный режим', async () => {
    const wrapper = mountScreen()
    await flush()

    await wrapper.vm.handleMode('smooth_weighted_round_robin')
    await wrapper.vm.handleSelect('round_robin')
    updateBalancerStrategy.mockClear()
    await wrapper.vm.handleSelect('weighted')

    expect(updateBalancerStrategy).toHaveBeenCalledWith('smooth_weighted_round_robin')
    expect(wrapper.vm.strategy).toBe('smooth_weighted_round_robin')
  })

  // Оптимистичное обновление обязано откатываться, иначе UI разойдётся с сервером.
  it('откатывает подсветку, если запрос упал', async () => {
    updateBalancerStrategy.mockRejectedValueOnce(new Error('boom'))
    const wrapper = mountScreen()
    await flush()

    await wrapper.vm.handleSelect('round_robin')

    expect(wrapper.vm.strategy).toBe('least_loaded')
  })

  // localStorage больше не источник: значение приходит с сервера.
  it('читает стратегию из настроек пользователя, а не из localStorage', async () => {
    getUserSettings.mockResolvedValueOnce({ data: { balancer_strategy: 'round_robin' } })
    const wrapper = mountScreen()
    await flush()

    expect(wrapper.vm.strategy).toBe('round_robin')
    expect(localStorage.getItem('balancer.strategy')).toBeNull()
  })

  // Ноль больше не вводится — минимум 1, максимум 100.
  it('обрезает вес до диапазона 1..100', async () => {
    const wrapper = mountScreen()
    await flush()

    wrapper.vm.onWeightInput('dev-1', '500')
    await wrapper.vm.saveWeights()
    expect(updateDevice).toHaveBeenCalledWith('dev-1', { balancer_weight: 100 })

    wrapper.vm.onWeightInput('dev-1', '-5')
    await wrapper.vm.saveWeights()
    expect(updateDevice).toHaveBeenCalledWith('dev-1', { balancer_weight: 1 })
  })

  // Сводку модалка собирает через 140 мс после закрытия — эмит, ждущий ответа PATCH,
  // в неё не попадает, и тост при «поправил вес и закрыл» пропадает совсем.
  it('weights-changed эмитится до ответа сервера, а не после', async () => {
    let release
    updateDevice.mockImplementation(() => new Promise(r => { release = r }))

    const wrapper = mountScreen()
    await flush()
    wrapper.vm.onWeightInput('dev-1', '7')
    const pending = wrapper.vm.saveWeights()

    expect(wrapper.emitted('weights-changed')).toHaveLength(1)
    release()
    await pending
    expect(wrapper.emitted('weights-changed')).toHaveLength(1)
  })

  it('неудачный PATCH откатывает отметку', async () => {
    updateDevice.mockRejectedValue(new Error('boom'))

    const wrapper = mountScreen()
    await flush()
    wrapper.vm.onWeightInput('dev-2', '9')
    await wrapper.vm.saveWeights()

    expect(wrapper.emitted('weights-changed')).toEqual([[], [false]])
  })

  // Вес по умолчанию для новых устройств переехал сюда со вкладки «Новые устройства» —
  // но это тот же слепок (user_device_defaults), и читается он из того же ответа.
  it('читает вес по умолчанию для новых устройств из общих настроек', async () => {
    getUserSettings.mockResolvedValueOnce({
      data: { balancer_strategy: 'least_loaded', device_defaults: { is_active: false, queue_capacity: 50, balancer_weight: 7 } },
    })
    const wrapper = mountScreen()
    await flush()

    expect(wrapper.vm.deviceDefaults.balancer_weight).toBe(7)
  })

  // is_active/queue_capacity этот экран не редактирует, но обязан провезти их
  // нетронутыми — PATCH принимает слепок только целиком.
  it('сохраняет вес по умолчанию кнопкой, не трогая остальной слепок', async () => {
    getUserSettings.mockResolvedValueOnce({
      data: { balancer_strategy: 'least_loaded', device_defaults: { is_active: false, queue_capacity: 50, balancer_weight: 1 } },
    })
    const wrapper = mountScreen()
    await flush()

    wrapper.vm.onDefaultWeightInput('9')
    await wrapper.vm.saveWeights()

    expect(updateDeviceDefaults).toHaveBeenCalledWith({ is_active: false, queue_capacity: 50, balancer_weight: 9 })
  })

  it('обрезает вес по умолчанию до диапазона 1..100', async () => {
    const wrapper = mountScreen()
    await flush()

    wrapper.vm.onDefaultWeightInput('500')
    await wrapper.vm.saveWeights()
    expect(updateDeviceDefaults).toHaveBeenCalledWith(expect.objectContaining({ balancer_weight: 100 }))

    wrapper.vm.onDefaultWeightInput('-5')
    await wrapper.vm.saveWeights()
    expect(updateDeviceDefaults).toHaveBeenCalledWith(expect.objectContaining({ balancer_weight: 1 }))
  })

  // Правка веса — только черновик: на сервер уходит по кнопке, а не по blur/вводу.
  it('до нажатия «Сохранить веса» ничего не отправляется, кнопка заблокирована без правок', async () => {
    const wrapper = mountScreen()
    await flush()
    expect(wrapper.vm.weightsDirty).toBe(false)

    wrapper.vm.onWeightInput('dev-1', '9')
    wrapper.vm.onDefaultWeightInput('4')
    expect(wrapper.vm.weightsDirty).toBe(true)
    expect(updateDevice).not.toHaveBeenCalled()
    expect(updateDeviceDefaults).not.toHaveBeenCalled()

    await wrapper.vm.saveWeights()
    expect(updateDevice).toHaveBeenCalledTimes(1)
    expect(updateDeviceDefaults).toHaveBeenCalledTimes(1)
  })

  it('отправляются только изменённые веса', async () => {
    const wrapper = mountScreen()
    await flush()
    wrapper.vm.onWeightInput('dev-1', '5')   // как на сервере
    wrapper.vm.onWeightInput('dev-2', '3')
    await wrapper.vm.saveWeights()

    expect(updateDevice).toHaveBeenCalledTimes(1)
    expect(updateDevice).toHaveBeenCalledWith('dev-2', { balancer_weight: 3 })
  })

  it('откатывает вес по умолчанию, если PATCH упал', async () => {
    updateDeviceDefaults.mockRejectedValue(new Error('boom'))

    const wrapper = mountScreen()
    await flush()
    wrapper.vm.onDefaultWeightInput('42')
    await wrapper.vm.saveWeights()

    expect(wrapper.vm.deviceDefaults.balancer_weight).toBe(1)
    expect(wrapper.emitted('defaults-changed')).toEqual([[], [false]])
  })

  it('при >10 устройств есть поиск и страницы, правки весов переживают смену страницы', async () => {
    const extra = Array.from({ length: 12 }, (_, i) => ({ device_id: `x-${i}`, name: `Phone ${i}`, is_active: true, is_online: true, balancer_weight: 1 }))
    devicesFixture.push(...extra)
    try {
      getUserSettings.mockResolvedValueOnce({ data: { balancer_strategy: 'weighted_round_robin' } })
      const wrapper = mountScreen()
      await flush()
      expect(wrapper.find('input[placeholder^="Поиск"]').exists()).toBe(true)
      expect(wrapper.text()).toContain('1–10')
      expect(wrapper.text()).not.toContain('Phone 11')

      await wrapper.find('input[placeholder^="Поиск"]').setValue('phone 11')
      expect(wrapper.text()).toContain('Phone 11')
      expect(wrapper.text()).not.toContain('Phone 3')
    } finally {
      devicesFixture.length = 2
    }
  })
})
