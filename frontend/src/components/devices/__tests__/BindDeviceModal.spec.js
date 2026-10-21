import { describe, it, expect, vi, beforeEach } from 'vitest'
import { shallowMount, flushPromises } from '@vue/test-utils'

const handlers = {}

vi.mock('qrcode', async () => {
  // Разбор опций — настоящий: библиотека принимает только hex, на var(--…) toDataURL падает
  const { getOptions } = await vi.importActual('qrcode/lib/renderer/utils')
  return {
    default: { toDataURL: vi.fn(async (_, opts) => { getOptions(opts); return 'data:image/png;base64,' }) },
  }
})
vi.mock('../../../api/devices', () => ({
  createConnectLink: vi.fn(() => Promise.resolve({
    connect_url: 'https://panel.local/connect/abc',
    expires_at: Math.floor(Date.now() / 1000) + 600,
    session_id: 'abc',
  })),
  getDevice: vi.fn(() => Promise.resolve({ device_id: 'dev-1', name: 'Pixel 7' })),
}))
vi.mock('../../../composables/useToast', () => ({
  emitToast: vi.fn(),
}))
vi.mock('../../../composables/useServerEvents', () => ({
  useServerEvents: () => ({
    on: (kind, fn) => { handlers[kind] = fn; return () => { delete handlers[kind] } },
  }),
}))

import { getDevice } from '../../../api/devices'
import { emitToast } from '../../../composables/useToast'
import BindDeviceModal from '../BindDeviceModal.vue'

describe('BindDeviceModal — автозакрытие по SSE', () => {
  beforeEach(() => {
    emitToast.mockClear()
    getDevice.mockClear()
  })

  it('закрывается и показывает тост при bound-событии своей сессии', async () => {
    const wrapper = shallowMount(BindDeviceModal, { global: { stubs: { teleport: true } } })
    await flushPromises()

    await handlers['bound:abc']('{"deviceId":"dev-1"}')
    await flushPromises()

    expect(getDevice).toHaveBeenCalledWith('dev-1')
    expect(emitToast).toHaveBeenCalledWith(expect.objectContaining({
      text: 'Устройство «Pixel 7» успешно привязано',
    }))
    expect(wrapper.emitted('close')).toBeTruthy()
  })
})

describe('BindDeviceModal — QR-код', () => {
  it('рисует QR по сгенерированной ссылке', async () => {
    const wrapper = shallowMount(BindDeviceModal, {
      global: { stubs: { teleport: true, JbModal: { template: '<div><slot /></div>' } } },
    })
    await flushPromises()

    expect(wrapper.find('img.cdm-qr-img').exists()).toBe(true)
  })
})
