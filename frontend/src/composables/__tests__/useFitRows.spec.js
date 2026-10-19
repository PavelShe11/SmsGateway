import { describe, it, expect, vi, beforeAll, afterAll } from 'vitest'
import { defineComponent, h, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { useFitRows } from '../useFitRows'

// jsdom не раскладывает страницу: высоты берём из data-h.
const fakeHeight = { configurable: true, get() { return Number(this.dataset?.h ?? 0) } }
let saved

function render(height, headHeight, opts) {
  let fit
  const Host = defineComponent({
    setup() {
      const el = ref(null)
      fit = useFitRows(el, opts)
      return () => h('div', { ref: el, 'data-h': height }, [h('table', [h('thead', { 'data-h': headHeight })])])
    },
  })
  mount(Host)
  return fit
}

describe('useFitRows', () => {
  beforeAll(() => {
    saved = {
      clientHeight: Object.getOwnPropertyDescriptor(Element.prototype, 'clientHeight'),
      offsetHeight: Object.getOwnPropertyDescriptor(HTMLElement.prototype, 'offsetHeight'),
    }
    Object.defineProperty(Element.prototype, 'clientHeight', fakeHeight)
    Object.defineProperty(HTMLElement.prototype, 'offsetHeight', fakeHeight)
    vi.stubGlobal('ResizeObserver', class { observe() {} disconnect() {} })
  })
  afterAll(() => {
    Object.defineProperty(Element.prototype, 'clientHeight', saved.clientHeight)
    Object.defineProperty(HTMLElement.prototype, 'offsetHeight', saved.offsetHeight)
    vi.unstubAllGlobals()
  })

  it('берёт столько строк, сколько влезает, и растягивает их до края (с запасом 1px)', () => {
    const fit = render(401, 35) // под строки 401 - 35 - 1 = 365
    expect(fit.count).toBe(10)
    expect(fit.rowH).toBeCloseTo(36.5)
    expect(fit.full(10)).toBe(true)
    expect(fit.full(7)).toBe(false) // неполная страница не растягивается на всю высоту
  })

  it('не тянет строки выше max: тогда до края они не достают', () => {
    const fit = render(100, 0) // 99 / 2 = 49.5 > 48
    expect(fit.count).toBe(2)
    expect(fit.rowH).toBe(48)
    expect(fit.full(2)).toBe(false)
  })
})
