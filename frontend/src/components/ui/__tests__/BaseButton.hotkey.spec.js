import { describe, it, expect, vi, beforeAll, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import BaseButton from '../BaseButton.vue'
import JbModal from '../JbModal.vue'
import { installHotkeys } from '../../../composables/hotkeys'

// jsdom не считает раскладку — без подмены кнопки считались бы невидимыми
vi.spyOn(Element.prototype, 'getClientRects').mockReturnValue([{}])

const keydown = (code, opts = {}) =>
  document.dispatchEvent(new KeyboardEvent('keydown', { code, key: opts.key ?? 'x', bubbles: true, cancelable: true, ...opts }))

let wrappers = []
const mountAttached = (comp, opts = {}) => { const w = mount(comp, { attachTo: document.body, ...opts }); wrappers.push(w); return w }

beforeAll(() => installHotkeys())
afterEach(() => { wrappers.forEach(w => w.unmount()); wrappers = [] })

describe('BaseButton hotkey', () => {
  it('сочетание нажимает кнопку, подсказка и title показывают аккорд', async () => {
    const onClick = vi.fn()
    const w = mountAttached(BaseButton, { props: { hotkey: 'ctx.retry', onClick }, slots: { default: 'Повторить' } })
    keydown('KeyR', { ctrlKey: true })
    expect(onClick).toHaveBeenCalledOnce()
    expect(w.attributes('title')).toBe('Ctrl+R')
    expect(w.find('.az-kh').text()).toBe('Ctrl+R')
  })

  it('заблокированная кнопка на сочетание не реагирует', () => {
    const onClick = vi.fn()
    mountAttached(BaseButton, { props: { hotkey: 'ctx.retry', disabled: true, onClick } })
    keydown('KeyR', { ctrlKey: true })
    expect(onClick).not.toHaveBeenCalled()
  })

  it('в открытой JbModal ⌘↵ жмёт кнопку модалки, а не страницы; Esc закрывает модалку', () => {
    const pageClick = vi.fn()
    const modalClick = vi.fn()
    const onClose = vi.fn()
    mountAttached(defineComponent({
      render: () => h('div', [
        h(BaseButton, { hotkey: 'ctx.primary', onClick: pageClick }, () => 'Страница'),
        h(JbModal, { open: true, title: 'Окно', onClose }, () =>
          h(BaseButton, { hotkey: 'ctx.primary', onClick: modalClick }, () => 'OK')),
      ]),
    }))
    keydown('Enter', { ctrlKey: true, key: 'Enter' })
    expect(modalClick).toHaveBeenCalledOnce()
    expect(pageClick).not.toHaveBeenCalled()
    keydown('Escape', { key: 'Escape' })
    expect(onClose).toHaveBeenCalledOnce()
  })
})
