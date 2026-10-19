import { describe, it, expect, vi, beforeAll, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, ref } from 'vue'
import { installHotkeys, useHotkey, useEscLayer, hkState, hotkeyText } from '../hotkeys'

// jsdom не считает раскладку: getClientRects() у любого элемента пуст, и обработчики
// с el считались бы невидимыми. Видимость здесь не проверяется — подменяем.
vi.spyOn(Element.prototype, 'getClientRects').mockReturnValue([{}])

// userAgent jsdom — не Mac, поэтому модификатор — Ctrl
const keydown = (code, { target = document, ...opts } = {}) => {
  const e = new KeyboardEvent('keydown', { code, key: opts.key ?? 'x', bubbles: true, cancelable: true, ...opts })
  target.dispatchEvent(e)
  return e
}

let wrappers = []
function harness(setup, render = () => h('div')) {
  const w = mount(defineComponent({ setup() { const r = setup(); return () => render(r) } }), { attachTo: document.body })
  wrappers.push(w)
  return w
}

beforeAll(() => installHotkeys())
afterEach(() => { wrappers.forEach(w => w.unmount()); wrappers = [] })

describe('hotkeys', () => {
  it('аккорд запускает зарегистрированную команду и гасит действие браузера', () => {
    const fn = vi.fn()
    harness(() => useHotkey('ctx.copy', fn))
    const e = keydown('KeyD', { ctrlKey: true })
    expect(fn).toHaveBeenCalledOnce()
    expect(e.defaultPrevented).toBe(true)
  })

  it('без зарегистрированной команды аккорд остаётся браузеру', () => {
    const e = keydown('KeyD', { ctrlKey: true })
    expect(e.defaultPrevented).toBe(false)
  })

  it('при открытой модалке ⌘R уходит в модалку, а не в обработчики страницы', () => {
    const pageFn = vi.fn()
    const pageNoElFn = vi.fn()
    const modalFn = vi.fn()
    harness(() => {
      const pageBtn = ref(null)
      const modalBtn = ref(null)
      useHotkey('sms.refresh', pageNoElFn)                      // без el — глушится модалкой
      useHotkey('ctx.retry', pageFn, { el: pageBtn })           // вне верхнего слоя
      useHotkey('ctx.retry', modalFn, { el: modalBtn })
      return { pageBtn, modalBtn }
    }, ({ pageBtn, modalBtn }) => h('div', [
      h('button', { ref: pageBtn }),
      h('div', { 'data-hk-layer': 'modal' }, [h('button', { ref: modalBtn })]),
    ]))
    keydown('KeyR', { ctrlKey: true })
    expect(modalFn).toHaveBeenCalledOnce()
    expect(pageFn).not.toHaveBeenCalled()
    expect(pageNoElFn).not.toHaveBeenCalled()
  })

  it('⌘G, затем буква — переход по последовательности', () => {
    const fn = vi.fn()
    harness(() => useHotkey('nav.sms', fn))
    keydown('KeyG', { ctrlKey: true })
    expect(hkState.pending).toBe(true)
    keydown('KeyS')
    expect(fn).toHaveBeenCalledOnce()
    expect(hkState.pending).toBe(false)
  })

  it('команда с noType не срабатывает, пока фокус в поле ввода', () => {
    const fn = vi.fn()
    const w = harness(() => useHotkey('ctx.all', fn), () => h('input'))
    const input = w.find('input').element
    keydown('KeyA', { ctrlKey: true, target: input })
    expect(fn).not.toHaveBeenCalled()
    keydown('KeyA', { ctrlKey: true })
    expect(fn).toHaveBeenCalledOnce()
  })

  it('Esc закрывает только верхний слой', () => {
    const closeLower = vi.fn()
    const closeUpper = vi.fn()
    harness(() => useEscLayer(true, closeLower))
    harness(() => useEscLayer(true, closeUpper))
    keydown('Escape', { key: 'Escape' })
    expect(closeUpper).toHaveBeenCalledOnce()
    expect(closeLower).not.toHaveBeenCalled()
  })

  it('после размонтирования обработчик снимается', () => {
    const fn = vi.fn()
    const w = harness(() => useHotkey('ctx.copy', fn))
    w.unmount(); wrappers = []
    keydown('KeyD', { ctrlKey: true })
    expect(fn).not.toHaveBeenCalled()
  })

  it('текст подсказки собирается из аккорда и второй клавиши', () => {
    expect(hotkeyText('ctx.retry')).toBe('Ctrl+R')
    expect(hotkeyText('nav.sms')).toBe('Ctrl+G S')
  })
})
