import { describe, it, expect } from 'vitest'
import { ref, nextTick } from 'vue'
import { useSelection } from '../useSelection'

describe('useSelection', () => {
  it('строка, ушедшая из списка, снимается: иначе действие над выделенными задело бы невидимую', async () => {
    const ids = ref([1, 2, 3])
    const { selected, toggleSel } = useSelection(() => ids.value)
    toggleSel(1)
    toggleSel(2)
    ids.value = [2, 3, 4]
    await nextTick()
    expect([...selected.value]).toEqual([2])
  })

  it('«выбрать все» — весь список, повторный клик по строке снимает её', () => {
    const { selected, toggleSel, selectAll, clearSel } = useSelection(() => [1, 2, 3])
    selectAll()
    toggleSel(2)
    expect([...selected.value]).toEqual([1, 3])
    clearSel()
    expect(selected.value.size).toBe(0)
  })
})
