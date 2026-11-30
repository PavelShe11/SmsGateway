import { describe, it, expect, vi } from 'vitest'
import { nextTick } from 'vue'
import { mount } from '@vue/test-utils'
import Pagination from '../Pagination.vue'

const render = props => mount(Pagination, { props: { page: 1, totalPages: 1, pageSize: 10, ...props } }).text()

describe('Pagination', () => {
  it('переключает три группы на две по ширине панели и сохраняет переходы', async () => {
    let resize
    const disconnect = vi.fn()
    vi.stubGlobal('ResizeObserver', class {
      constructor(callback) { resize = callback }
      observe() {}
      disconnect() { disconnect() }
    })
    const wrapper = mount(Pagination, { props: { page: 10, totalPages: 20, total: 200, pageSize: 10 } })
    const numbers = () => wrapper.findAll('button[aria-label]').map(button => Number(button.text()))
    const ellipses = () => (wrapper.text().match(/…/g) || []).length
    try {
      resize([{ contentRect: { width: 900 } }])
      await nextTick()
      expect(numbers()).toEqual([1, 2, 9, 10, 11, 19, 20])
      expect(ellipses()).toBe(2)
      resize([{ contentRect: { width: 320 } }])
      await nextTick()
      expect(numbers()).toEqual([1, 2, 9, 10, 11, 19, 20])
      expect(ellipses()).toBe(2)
      resize([{ contentRect: { width: 280 } }])
      await nextTick()
      expect(numbers()).toEqual([1, 9, 10, 11])
      expect(ellipses()).toBe(1)
      expect(wrapper.find('[aria-current="page"]').text()).toBe('10')
      await wrapper.find('[aria-label="Страница 11"]').trigger('click')
      expect(wrapper.emitted('page').at(-1)).toEqual([11])
      await wrapper.setProps({ page: 1 })
      expect(numbers()).toEqual([1, 2, 3, 20])
      await wrapper.setProps({ page: 20 })
      expect(numbers()).toEqual([1, 19, 20])
      expect(ellipses()).toBe(1)
      await wrapper.setProps({ page: 2, totalPages: 3 })
      expect(numbers()).toEqual([1, 2, 3])
      expect(ellipses()).toBe(0)
    } finally {
      wrapper.unmount()
      vi.unstubAllGlobals()
    }
    expect(disconnect).toHaveBeenCalledOnce()
  })

  it('видна и на единственной странице: иначе таблица меняет высоту при смене фильтра', () => {
    expect(render({ total: 6 })).toContain('1–6 из 6')
  })

  it('пустой список — «0 из 0», а не «1–0»', () => {
    const text = render({ total: 0 })
    expect(text).toContain('0 из 0')
    expect(text).not.toContain('1–0')
  })

  it('показывает диапазон записей под кнопками', () => {
    const wrapper = mount(Pagination, { props: { page: 4, totalPages: 6, total: 60, pageSize: 10 } })
    expect(wrapper.element.lastElementChild.textContent).toContain('31–40 из 60')
    wrapper.unmount()
  })
})
