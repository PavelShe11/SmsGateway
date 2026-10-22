import { ref, watch } from 'vue'

// Выделенные строки таблицы — всегда часть списка ids(): строка, ушедшая из него (живое обновление,
// смена фильтра, удаление), снимается, иначе действие над выделенными задело бы невидимую строку.
export function useSelection(ids) {
  const selected = ref(new Set())
  watch(ids, list => {
    const keep = [...selected.value].filter(id => list.includes(id))
    if (keep.length < selected.value.size) selected.value = new Set(keep)
  })
  return {
    selected,
    toggleSel(id) {
      const next = new Set(selected.value)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      selected.value = next
    },
    selectAll() { selected.value = new Set(ids()) },
    clearSel() { selected.value = new Set() },
  }
}
