import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { shallowMount, flushPromises } from '@vue/test-utils'

const handlers = {}
let resyncFn = null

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
  getConnectLinkStatus: vi.fn(() => Promise.resolve({ status: 'pending' })),
}))
vi.mock('../../../composables/useToast', () => ({
  emitToast: vi.fn(),
}))
vi.mock('../../../composables/useServerEvents', () => ({
  useServerEvents: () => ({
    on: (kind, fn) => { handlers[kind] = fn; return () => { delete handlers[kind] } },
    onResync: (fn) => { resyncFn = fn; return () => { resyncFn = null } },
  }),
}))

import { createConnectLink, getConnectLinkStatus, getDevice } from '../../../api/devices'
import { emitToast } from '../../../composables/useToast'
import BindDeviceModal from '../BindDeviceModal.vue'

describe('BindDeviceModal — автозакрытие по SSE', () => {
  beforeEach(() => {
    emitToast.mockClear()
    getDevice.mockClear()
    getConnectLinkStatus.mockClear()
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

describe('BindDeviceModal — сверка статуса сессии', () => {
  const mountModal = async () => {
    const wrapper = shallowMount(BindDeviceModal, {
      global: { stubs: { teleport: true, JbModal: { template: '<div><slot /></div>' } } },
    })
    await flushPromises()
    return wrapper
  }

  beforeEach(() => {
    emitToast.mockClear()
    getConnectLinkStatus.mockReset()
    getConnectLinkStatus.mockResolvedValue({ status: 'pending' })
  })

  it('при переподключении SSE закрывается, если сессия уже привязана', async () => {
    getConnectLinkStatus.mockResolvedValue({ status: 'bound', device_id: 'dev-1' })
    const wrapper = await mountModal()

    await resyncFn()
    await flushPromises()

    expect(getConnectLinkStatus).toHaveBeenCalledWith('abc')
    expect(wrapper.emitted('close')).toBeTruthy()
    expect(emitToast).toHaveBeenCalledWith(expect.objectContaining({
      text: 'Устройство «Pixel 7» успешно привязано',
    }))
  })

  it('при pending и при ошибке статуса диалог остаётся открытым', async () => {
    const wrapper = await mountModal()

    await resyncFn()
    getConnectLinkStatus.mockRejectedValue({ response: { status: 404 } })
    await resyncFn()
    await flushPromises()

    expect(wrapper.emitted('close')).toBeFalsy()
  })

  it('событие и сверка статуса вместе закрывают диалог один раз', async () => {
    getConnectLinkStatus.mockResolvedValue({ status: 'bound', device_id: 'dev-1' })
    const wrapper = await mountModal()

    await handlers['bound:abc']('{"deviceId":"dev-1"}')
    await resyncFn()
    await flushPromises()

    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(emitToast).toHaveBeenCalledTimes(1)
  })

  describe('по истечении таймера', () => {
    beforeEach(() => {
      // setTimeout остаётся настоящим: на нём держится flushPromises
      vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval', 'Date'] })
      createConnectLink.mockResolvedValueOnce({
        connect_url: 'https://panel.local/connect/abc',
        expires_at: Math.floor(Date.now() / 1000) + 2,
        session_id: 'abc',
      })
    })
    afterEach(() => vi.useRealTimers())

    it('закрывается, если за время аварии сессия привязалась', async () => {
      getConnectLinkStatus.mockResolvedValue({ status: 'bound', device_id: 'dev-1' })
      const wrapper = await mountModal()

      vi.advanceTimersByTime(3000)
      await flushPromises()

      expect(wrapper.emitted('close')).toBeTruthy()
      expect(wrapper.find('.cdm-expired-overlay').exists()).toBe(false)
    })

    it('показывает «истекло», если сессия так и не привязалась', async () => {
      getConnectLinkStatus.mockRejectedValue({ response: { status: 404 } })
      const wrapper = await mountModal()

      vi.advanceTimersByTime(3000)
      await flushPromises()

      expect(wrapper.emitted('close')).toBeFalsy()
      expect(wrapper.find('.cdm-expired-overlay').exists()).toBe(true)
    })
  })
})
