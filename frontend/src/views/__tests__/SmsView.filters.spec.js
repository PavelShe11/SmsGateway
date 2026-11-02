import { describe, it, expect, vi, beforeEach } from 'vitest'
import { shallowMount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }), useRouter: () => ({ push: vi.fn() }) }))
vi.mock('../../api/sms', () => ({
  getSms: vi.fn(() => Promise.resolve({ sms_list: [], pagination: { page: 1, page_size: 10 } })),
  getSmsCounters: vi.fn(() => Promise.resolve({})),
  sendSms: vi.fn(), deleteSms: vi.fn(), cancelSms: vi.fn(),
}))
vi.mock('../../api/devices', () => ({ getDevices: vi.fn(() => Promise.resolve([])) }))
vi.mock('../../composables/useToast', () => ({ emitToast: vi.fn() }))
vi.mock('../../composables/useServerEvents', async () => {
  const { ref } = await import('vue')
  return { useServerEvents: () => ({ on: () => () => {}, degraded: ref(false) }) }
})

import { useSmsStore } from '../../stores/sms'
import SmsView from '../SmsView.vue'
import BaseSelect from '../../components/ui/BaseSelect.vue'
import BaseInput from '../../components/ui/BaseInput.vue'
import TabStrip from '../../components/ui/TabStrip.vue'

// Фильтры живут в сторе и переживают уход со страницы — контролы при возврате должны показать их, а не «Все».
async function controlsAfterReturn(filters) {
  Object.assign(useSmsStore().filters, filters)
  const wrapper = shallowMount(SmsView, { global: { stubs: { teleport: true } } })
  await flushPromises()
  const select = label => wrapper.findAllComponents(BaseSelect).find(s => s.props('options').some(o => o.label === label))
  return {
    direction: select('Входящие').props('modelValue'),
    device: select('Все устройства').props('modelValue'),
    search: wrapper.findAllComponents(BaseInput).find(i => i.props('hotkey') === 'sms.search').props('modelValue'),
    tab: wrapper.findComponent(TabStrip).props('modelValue'),
  }
}

describe('SmsView — фильтры после возврата на страницу', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.stubGlobal('localStorage', { getItem: () => null, setItem: () => {}, removeItem: () => {} })
    vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
  })

  it('показывают фильтр, которым отфильтрован список', async () => {
    expect(await controlsAfterReturn({ direction: 'incoming', status: ['pending'], search: '+7921', device: 'dev-1' }))
      .toEqual({ direction: 'incoming', device: 'dev-1', search: '+7921', tab: 'pending' })
  })

  it('вкладка «Errors» — это две ошибки разом', async () => {
    expect((await controlsAfterReturn({ status: ['send_error', 'delivery_error'] })).tab).toBe('errors')
  })

  it('вкладка Received передаёт фильтр и показывает счётчик', async () => {
    const sms = useSmsStore()
    sms.counters.received = 7
    const wrapper = shallowMount(SmsView, { global: { stubs: { teleport: true } } })
    await flushPromises()
    const tabs = wrapper.findComponent(TabStrip)
    expect(tabs.props('tabs')).toContainEqual({ id: 'received', label: 'Received', count: 7 })
    tabs.vm.$emit('update:modelValue', 'received')
    await flushPromises()
    expect(sms.filters.status).toEqual(['received'])
    const { getSms } = await import('../../api/sms')
    expect(getSms).toHaveBeenLastCalledWith(expect.objectContaining({ status: ['received'] }), expect.anything())
    wrapper.unmount()
  })

  it('без фильтров — всё по умолчанию', async () => {
    expect(await controlsAfterReturn({}))
      .toEqual({ direction: 'all', device: '', search: '', tab: 'all' })
  })
})
