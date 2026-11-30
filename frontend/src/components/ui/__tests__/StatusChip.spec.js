import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import StatusChip from '../StatusChip.vue'

describe('StatusChip', () => {
  it('показывает принятую устройством SMS', () => {
    const wrapper = mount(StatusChip, { props: { status: 'on_device' } })
    expect(wrapper.text()).toBe('На устройстве')
    wrapper.unmount()
  })
  it.each(['pending', 'received', 'canceled', 'on_device', 'sent', 'delivered', 'send_error', 'delivery_error'])('показывает иконку и подпись статуса %s', status => {
    const wrapper = mount(StatusChip, { props: { status, size: 'sm' } })
    expect(wrapper.find('svg path').exists()).toBe(true)
    expect(wrapper.text().length).toBeGreaterThan(0)
    wrapper.unmount()
  })
})
