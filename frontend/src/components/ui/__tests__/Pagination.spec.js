import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import Pagination from '../Pagination.vue'

const render = props => mount(Pagination, { props: { page: 1, totalPages: 1, pageSize: 10, ...props } }).text()

describe('Pagination', () => {
  it('видна и на единственной странице: иначе таблица меняет высоту при смене фильтра', () => {
    expect(render({ total: 6 })).toContain('1–6 из 6')
  })

  it('пустой список — «0 из 0», а не «1–0»', () => {
    const text = render({ total: 0 })
    expect(text).toContain('0 из 0')
    expect(text).not.toContain('1–0')
  })
})
