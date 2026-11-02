import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import SmsDetailDrawer from '../SmsDetailDrawer.vue'

const formatDate = ts => new Date(ts).toLocaleString('ru-RU', {
  year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit',
})

function mountDrawer(status_at) {
  return mount(SmsDetailDrawer, {
    props: { detail: {
      id: 'sms-1', direction: 'outgoing', status: 'delivered',
      created_at: '2026-11-02T10:00:00Z', updated_at: '2026-11-02T10:00:20Z', status_at,
    } },
    global: { plugins: [createPinia()], stubs: { KeyHint: true, BaseButton: true } },
  })
}

describe('SmsDetailDrawer timestamps', () => {
  it('shows distinct status, creation and DB update dates with seconds', () => {
    const wrapper = mountDrawer('2026-11-02T10:00:10Z')
    const text = wrapper.text()
    expect(text).toContain('Время статуса')
    expect(text).toContain('Создано')
    expect(text).toContain('Запись обновлена')
    for (const ts of ['2026-11-02T10:00:00Z', '2026-11-02T10:00:10Z', '2026-11-02T10:00:20Z']) {
      expect(text).toContain(formatDate(ts))
    }
    wrapper.unmount()
  })

  it('shows an unknown status time instead of the DB update date', () => {
    const wrapper = mountDrawer(null)
    const label = wrapper.findAll('div').find(el => el.text() === 'Время статуса')
    expect(label.element.parentElement.textContent).toContain('—')
    expect(label.element.parentElement.textContent).not.toContain(formatDate('2026-11-02T10:00:20Z'))
    wrapper.unmount()
  })
})
