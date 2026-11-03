import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import DashboardDeviceList from '../DashboardDeviceList.vue'

describe('DashboardDeviceList', () => {
  afterEach(() => vi.useRealTimers())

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
