import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import DashboardDeviceList from '../DashboardDeviceList.vue'

describe('DashboardDeviceList', () => {
  afterEach(() => vi.useRealTimers())

  it('показывает online независимо от готовности и сохраняет offline', async () => {
    const d = { device_id: 'one', name: 'Phone', is_online: true, status: 'syncing', queue: 0 }
    const wrapper = mount(DashboardDeviceList, { props: { devices: [d] } })
    expect(wrapper.text()).toContain('online')
    await wrapper.setProps({ devices: [{ ...d, status: 'ready' }] })
    expect(wrapper.text()).toContain('online')
    expect(wrapper.text()).not.toContain('синхронизация')
    expect(wrapper.text()).not.toContain('готов')
    await wrapper.setProps({ devices: [{ ...d, status: 'ready', is_online: false }] })
    expect(wrapper.text()).toContain('offline')
    expect(wrapper.text()).not.toContain('online')
    wrapper.unmount()
  })

  it('скрывает короткий всплеск очереди и показывает устойчивое значение', async () => {
    vi.useFakeTimers()
    const device = { device_id: 'one', name: 'Phone', is_online: true, queue: 0 }
    const wrapper = mount(DashboardDeviceList, { props: { devices: [device] } })
    await wrapper.setProps({ devices: [{ ...device, queue: 1 }] })
    await vi.advanceTimersByTimeAsync(200)
    expect(wrapper.text()).not.toContain('в очереди')
    await wrapper.setProps({ devices: [device] })
    await vi.advanceTimersByTimeAsync(400)
    expect(wrapper.text()).not.toContain('в очереди')
    await wrapper.setProps({ devices: [{ ...device, queue: 2 }] })
    await vi.advanceTimersByTimeAsync(400)
    expect(wrapper.text()).toContain('2 в очереди')
    await wrapper.setProps({ devices: [device] })
    expect(wrapper.text()).not.toContain('в очереди')
    wrapper.unmount()
  })
})
