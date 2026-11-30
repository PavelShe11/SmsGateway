import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import WebhookEditModal from '../WebhookEditModal.vue'
import { useWebhooksStore } from '../../../stores/webhooks'

vi.mock('../../../api/webhooks', () => ({ updateWebhookEvents: vi.fn(), getWebhooks: vi.fn(), toggleWebhook: vi.fn(), deleteWebhook: vi.fn() }))
import { updateWebhookEvents } from '../../../api/webhooks'

describe('WebhookEditModal', () => {
  beforeEach(() => { setActivePinia(createPinia()); vi.resetAllMocks() })
  it('preserves selection on failure and resets on reopening, then saves response', async () => {
    const hook = { id: '1', url: 'https://example.com', events: ['sms:received'] }
    const store = useWebhooksStore()
    store.hooks = [hook]
    const wrapper = mount(WebhookEditModal, { global: { stubs: { JbModal: { template: '<div><slot /></div>' } } }, props: { open: true, hook } })
    const boxes = wrapper.findAll('[role=checkbox]')
    expect(wrapper.text()).toContain(hook.url)
    await boxes[0].trigger('click')
    updateWebhookEvents.mockRejectedValueOnce(new Error('failure'))
    await wrapper.findAll('button').find(b => b.text().includes('Сохранить')).trigger('click')
    await flushPromises()
    expect(wrapper.find('[role=alert]').exists()).toBe(true)
    expect(boxes[0].attributes('aria-checked')).toBe('true')
    expect(wrapper.emitted('close')).toBeUndefined()
    await wrapper.setProps({ open: false })
    await wrapper.setProps({ open: true })
    expect(wrapper.findAll('[role=checkbox]')[0].attributes('aria-checked')).toBe('false')
    updateWebhookEvents.mockResolvedValueOnce({ ...hook, events: ['sms:received'] })
    await wrapper.findAll('button').find(b => b.text().includes('Сохранить')).trigger('click')
    await flushPromises()
    expect(updateWebhookEvents).toHaveBeenLastCalledWith('1', ['sms:received'])
    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(store.hooks[0].events).toEqual(['sms:received'])
  })
})
