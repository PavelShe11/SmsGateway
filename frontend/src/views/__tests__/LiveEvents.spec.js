import { describe, it, expect, vi, beforeEach } from 'vitest'
import { shallowMount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

// ApiKeysView через useFitRows ставит ResizeObserver, которого в jsdom нет.
vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} unobserve() {} })

const handlers = {}
const off = vi.fn()

vi.mock('../../composables/useServerEvents', () => ({
  useServerEvents: () => ({
    on: (kind, fn) => { handlers[kind] = fn; return () => { off(kind); delete handlers[kind] } },
    onResync: () => () => {},
    degraded: { value: false },
  }),
}))
vi.mock('../../api/apiKeys', () => ({
  getApiKeys: vi.fn(() => Promise.resolve([])),
  createApiKey: vi.fn(),
  deleteApiKey: vi.fn(),
  toggleApiKey: vi.fn(),
}))
vi.mock('../../api/webhooks', () => ({
  getWebhooks: vi.fn(() => Promise.resolve([])),
  toggleWebhook: vi.fn(),
  deleteWebhook: vi.fn(),
  createWebhook: vi.fn(),
  getWebhookCredentials: vi.fn(),
  verifyWebhook: vi.fn(),
}))

import { getApiKeys } from '../../api/apiKeys'
import { getWebhooks } from '../../api/webhooks'
import ApiKeysView from '../ApiKeysView.vue'
import WebhooksView from '../WebhooksView.vue'

describe('живое обновление экранов по SSE', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    getApiKeys.mockClear()
    getWebhooks.mockClear()
    off.mockClear()
  })

  it('ключи API перечитываются по событию api_key', async () => {
    shallowMount(ApiKeysView)
    await flushPromises()
    expect(getApiKeys).toHaveBeenCalledTimes(1)

    handlers.api_key()
    await flushPromises()

    expect(getApiKeys).toHaveBeenCalledTimes(2)
  })

  it('вебхуки перечитываются по событию webhook', async () => {
    shallowMount(WebhooksView)
    await flushPromises()
    expect(getWebhooks).toHaveBeenCalledTimes(1)

    handlers.webhook()
    await flushPromises()

    expect(getWebhooks).toHaveBeenCalledTimes(2)
  })

  it('подписка снимается при уходе с экрана', async () => {
    const keys = shallowMount(ApiKeysView)
    const hooks = shallowMount(WebhooksView)
    await flushPromises()

    keys.unmount()
    hooks.unmount()

    expect(off).toHaveBeenCalledWith('api_key')
    expect(off).toHaveBeenCalledWith('webhook')
  })
})
