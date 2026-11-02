import { describe, expect, it, vi } from 'vitest'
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

describe('DashboardRecentSms devices', () => {
  it.each([
    [{ device_took_id: 'taken-id', device_took_name: 'Sender', requested_device_id: 'requested-id' }, [], 'Sender', 'taken-id'],
    [{ requested_device_id: 'requested-id' }, [{ device_id: 'requested-id', name: 'Requested phone' }], 'Requested phone', 'requested-id'],
    [{ device_took_id: 'unknown-device' }, [], 'unknown-', 'unknown-device'],
  ])('shows the sending device and opens its page', async (fields, devices, label, id) => {
    const push = vi.fn()
    const wrapper = mount(DashboardRecentSms, {
      props: { recentSms: [{ id: 'sms-1', direction: 'outgoing', status: 'pending', ...fields }], devices },
      global: { mocks: { $router: { push } } },
    })
    expect(wrapper.find('button').text()).toBe(label)
    await wrapper.find('button').trigger('click')
    expect(push).toHaveBeenCalledWith('/devices/' + id)
    expect(wrapper.emitted('open')).toBeUndefined()
    wrapper.unmount()
  })

  it('leaves the device cell empty before automatic assignment', () => {
    const wrapper = mount(DashboardRecentSms, {
      props: { recentSms: [{ id: 'sms-1', direction: 'outgoing', status: 'pending' }] },
    })
    expect(wrapper.findAll('th').map(th => th.text())).toEqual(['time', 'dir', 'status', 'phone', 'device', 'text'])
    expect(wrapper.findAll('td')[4].text()).toBe('')
    wrapper.unmount()
  })
})
