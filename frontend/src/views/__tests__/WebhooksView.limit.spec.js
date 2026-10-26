import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import WebhooksView from '../WebhooksView.vue'
import { useWebhooksStore, WEBHOOK_LIMIT } from '../../stores/webhooks'

vi.mock('../../api/webhooks', () => ({
  getWebhooks: vi.fn(() => Promise.resolve([])),
  toggleWebhook: vi.fn(() => Promise.resolve()),
  deleteWebhook: vi.fn(() => Promise.resolve()),
  createWebhook: vi.fn(),
  getWebhookCredentials: vi.fn(),
  verifyWebhook: vi.fn(),
}))
vi.mock('../../composables/useServerEvents', () => ({
  useServerEvents: () => ({ on: () => () => {}, onResync: () => () => {}, degraded: { value: false } }),
}))

const hook = i => ({
  id: `w${i}`,
  url: `https://api.example.com/h${i}`,
  events: ['sms:created'],
  is_active: true,
  last_status_code: null,
  last_attempt_at: null,
  created_at: 1790249472,
})

describe('WebhooksView', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('блокирует создание на лимите', async () => {
    const wrapper = mount(WebhooksView)
    const store = useWebhooksStore()
    await flushPromises() // let the initial onMounted fetchHooks() (mocked empty) settle first

    store.hooks = Array.from({ length: WEBHOOK_LIMIT - 1 }, (_, i) => hook(i))
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).not.toContain('Достигнут лимит')

    store.hooks = Array.from({ length: WEBHOOK_LIMIT }, (_, i) => hook(i))
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).toContain('Достигнут лимит')
  })

  it('удаление убирает строку и освобождает место', async () => {
    const wrapper = mount(WebhooksView)
    const store = useWebhooksStore()
    await flushPromises() // let the initial onMounted fetchHooks() (mocked empty) settle first
    store.hooks = Array.from({ length: WEBHOOK_LIMIT }, (_, i) => hook(i))
    await wrapper.vm.$nextTick()

    await store.remove('w0')
    await wrapper.vm.$nextTick()
    expect(store.hooks).toHaveLength(WEBHOOK_LIMIT - 1)
    expect(wrapper.text()).not.toContain('Достигнут лимит')
  })
})
