import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import EmptyState from '../EmptyState.vue'
import { serverUnreachable } from '../../../api/client'

const props = { text: '// устройств не найдено', hint: 'Подключите устройство.' }

describe('EmptyState', () => {
  beforeEach(() => { serverUnreachable.value = false })

  it('показывает переданный текст, пока сервер отвечает', () => {
    const wrapper = mount(EmptyState, { props })
    expect(wrapper.text()).toContain('устройств не найдено')
    expect(wrapper.text()).not.toContain('нет соединения с сервером')
  })

  it('показывает заглушку, когда сервер недоступен', () => {
    serverUnreachable.value = true
    const wrapper = mount(EmptyState, { props })
    expect(wrapper.text()).toContain('нет соединения с сервером')
    expect(wrapper.text()).not.toContain('устройств не найдено')
  })

  it('не показывает заглушку, если данные загружены и пусто из-за фильтра', () => {
    serverUnreachable.value = true
    const wrapper = mount(EmptyState, { props: { ...props, hasData: true } })
    expect(wrapper.text()).toContain('устройств не найдено')
  })
})
