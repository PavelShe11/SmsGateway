import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import StatusChip from '../StatusChip.vue'

describe('StatusChip', () => {
  it.each(['pending', 'received', 'canceled', 'processing', 'sent', 'delivered', 'send_error', 'delivery_error'])('показывает иконку и подпись статуса %s', status => {
    const wrapper = mount(StatusChip, { props: { status, size: 'sm' } })
    expect(wrapper.find('svg path').exists()).toBe(true)
    expect(wrapper.text().length).toBeGreaterThan(0)
    wrapper.unmount()
  })
})
