import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import DashboardRecentSms from '../DashboardRecentSms.vue'

describe('DashboardRecentSms', () => {
  it('открывает выбранное сообщение по идентификатору', async () => {
    const wrapper = mount(DashboardRecentSms, {
      props: { recentSms: [{ id: 'sms-42', direction: 'incoming', status: 'received', message: 'hello' }] },
      global: { stubs: { transitionGroup: false } },
    })
    await wrapper.findAll('tr').at(-1).trigger('click')
    expect(wrapper.emitted('open')[0][0].id).toBe('sms-42')
    wrapper.unmount()
  })
})
