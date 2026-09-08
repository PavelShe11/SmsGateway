import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { flushPromises } from '@vue/test-utils'

const getUserSettings = vi.fn()
const updateDeviceDefaults = vi.fn()

vi.mock('../../../api/user', () => ({
  getUserSettings: (...a) => getUserSettings(...a),
  updateDeviceDefaults: (...a) => updateDeviceDefaults(...a),
}))
vi.mock('../../../composables/useToast', () => ({ emitToast: vi.fn() }))

import DeviceDefaultsScreen from '../DeviceDefaultsScreen.vue'

beforeEach(() => {
  getUserSettings.mockReset()
  updateDeviceDefaults.mockReset()
  getUserSettings.mockResolvedValue({
    data: { device_defaults: { is_active: false, queue_capacity: 100, balancer_weight: 9 } },
  })
  updateDeviceDefaults.mockResolvedValue({})
})

describe('DeviceDefaultsScreen', () => {
  it('заполняет форму слепком из общих настроек пользователя', async () => {
    const wrapper = mount(DeviceDefaultsScreen)
    await flushPromises()

    const numbers = wrapper.findAll('input[type="number"]')
    expect(numbers).toHaveLength(1)
    expect(numbers[0].element.value).toBe('100')
    expect(wrapper.find('input[type="checkbox"]').element.checked).toBe(false)
  })

  it('сохраняет по change и везёт вес балансировки нетронутым', async () => {
    const wrapper = mount(DeviceDefaultsScreen)
    await flushPromises()

    const capacity = wrapper.findAll('input[type="number"]')[0]
    await capacity.setValue(50)
    await capacity.trigger('change')
    await flushPromises()

    // balancer_weight редактируется на вкладке «Балансировка», но этот экран обязан
    // отправить его значением из слепка, а не 0/undefined — PATCH принимает все три
    // поля разом, и пропуск веса означал бы его обнуление на сервере.
    expect(updateDeviceDefaults).toHaveBeenCalledWith(
      expect.objectContaining({ queue_capacity: 50, balancer_weight: 9 }),
    )
    expect(wrapper.emitted('changed')).toBeTruthy()
  })

  it('откатывает форму, если сохранение не удалось', async () => {
    updateDeviceDefaults.mockRejectedValue(new Error('boom'))
    const wrapper = mount(DeviceDefaultsScreen)
    await flushPromises()

    const capacity = wrapper.findAll('input[type="number"]')[0]
    await capacity.setValue(50)
    await capacity.trigger('change')
    await flushPromises()

    expect(capacity.element.value).toBe('100')
    expect(wrapper.emitted('changed')).toBeFalsy()
  })
})
