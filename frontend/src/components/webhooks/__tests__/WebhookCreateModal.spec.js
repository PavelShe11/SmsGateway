import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import WebhookCreateModal from '../WebhookCreateModal.vue'
import { getWebhookCredentials, verifyWebhook, createWebhook } from '../../../api/webhooks'

vi.mock('../../../api/webhooks', () => ({
  getWebhookCredentials: vi.fn(() => Promise.resolve({ token: 'a'.repeat(64), secret: 'whsec_' + 'b'.repeat(40) })),
  verifyWebhook: vi.fn(),
  createWebhook: vi.fn(),
}))

const URL = 'https://api.example.com/hook'

const openModal = () => mount(WebhookCreateModal, { global: { stubs: { JbModal: { template: '<div><slot /></div>' } } }, props: { open: true, existingUrls: [] } })

async function goToStep2(wrapper, verified) {
  verifyWebhook.mockResolvedValueOnce({ verified })
  wrapper.vm.url = URL
  await wrapper.vm.submitUrl()
  await wrapper.vm.$nextTick()
}

describe('WebhookCreateModal', () => {
  beforeEach(() => vi.clearAllMocks())

  it('дубликат URL отбивается на первом шаге, до выдачи токена', async () => {
    const wrapper = mount(WebhookCreateModal, { global: { stubs: { JbModal: { template: '<div><slot /></div>' } } }, props: { open: true, existingUrls: [URL] } })
    wrapper.vm.url = URL
    await wrapper.vm.submitUrl()

    expect(wrapper.vm.step).toBe(1)
    expect(wrapper.vm.urlErr).toContain('уже существует')
    expect(getWebhookCredentials).not.toHaveBeenCalled()
  })

  it('показывает и токен, и секрет подписи', async () => {
    const wrapper = openModal()
    await goToStep2(wrapper, true)

    expect(wrapper.vm.token).toHaveLength(64)
    expect(wrapper.vm.secret).toMatch(/^whsec_/)
  })

  it('события недоступны, пока домен не подтверждён', async () => {
    const wrapper = openModal()
    await goToStep2(wrapper, false)

    expect(wrapper.vm.verified).toBe(false)
    expect(wrapper.text()).toContain('доступны после подтверждения домена')
  })

  it('после неудачной проверки кнопка блокируется на cooldown', async () => {
    vi.useFakeTimers()
    const wrapper = openModal()
    await goToStep2(wrapper, false)

    expect(wrapper.vm.cooldown).toBeGreaterThan(0)
    vi.advanceTimersByTime(wrapper.vm.cooldown * 1000)
    await wrapper.vm.$nextTick()
    expect(wrapper.vm.cooldown).toBe(0)
    vi.useRealTimers()
  })

  it('412 после успешной проверки возвращает модалку в состояние failed', async () => {
    const wrapper = openModal()
    await goToStep2(wrapper, true)

    createWebhook.mockRejectedValueOnce({ response: { status: 412 } })
    await wrapper.vm.submit()
    expect(wrapper.vm.check).toBe('failed')
  })

  it('409 после успешной проверки возвращает на первый шаг', async () => {
    const wrapper = openModal()
    await goToStep2(wrapper, true)

    createWebhook.mockRejectedValueOnce({ response: { status: 409 } })
    await wrapper.vm.submit()
    expect(wrapper.vm.step).toBe(1)
    expect(wrapper.vm.urlErr).toContain('уже существует')
  })
})
