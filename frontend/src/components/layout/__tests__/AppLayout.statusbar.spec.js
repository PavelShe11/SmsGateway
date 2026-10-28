import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { createPinia, setActivePinia } from 'pinia'
import { ref, reactive } from 'vue'

const route = reactive({ name: 'sms', path: '/sms', fullPath: '/sms', params: {} })
vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => ({ push: vi.fn() }) }))
vi.mock('../../../composables/useServerEvents', () => ({
  useServerEvents: () => ({ on: () => () => {}, degraded: ref(false) }),
}))
vi.mock('../../../composables/hotkeys', () => ({ useHotkey: vi.fn() }))
vi.mock('../../../api/stats', () => ({ getDashboardDevices: vi.fn() }))

import { getDashboardDevices } from '../../../api/stats'
import AppLayout from '../AppLayout.vue'

const stubs = { AppSidebar: true, AppIcon: true, HkButton: true, KeyHint: true, ToastHost: true, SettingsModal: true, RouterView: true }

describe('AppLayout statusbar', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.clearAllMocks()
    getDashboardDevices.mockResolvedValue({ summary: { online: 1, total: 2, total_queue: 3 } })
    global.ResizeObserver = class { observe() {} disconnect() {} }
  })

  it('не грузит сводку на дашборде', async () => {
    route.name = 'dashboard'
    mount(AppLayout, { global: { stubs } })
    await flushPromises()
    expect(getDashboardDevices).not.toHaveBeenCalled()
  })

  it('грузит сводку вне дашборда', async () => {
    route.name = 'sms'
    const w = mount(AppLayout, { global: { stubs } })
    await flushPromises()
    expect(getDashboardDevices).toHaveBeenCalledWith(0)
    expect(w.text()).toContain('1/2 online')
    expect(w.text()).toContain('3 in queue')
  })
})
