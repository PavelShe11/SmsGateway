import { reactive, watch, onMounted, onUpdated, onBeforeUnmount } from 'vue'

// Столько строк, сколько помещается без скролла; высота строки тянется в [min, max],
// чтобы нижняя грань последней строки легла ровно на край панели (useFitRows из v9).
// Таблице нужен класс .az-fit (style.css): он снимает вертикальные паддинги ячеек
// и рисует линии через box-shadow — бордеры в border-collapse сбивают сумму высот.
// fit.full(n) — n строк заполняют область: таблица с .az-full растягивается на 100%,
// и браузер раздаёт строкам доли пикселя, которые clientHeight/offsetHeight теряют
// на округлении. Поэтому rowH считается с запасом в 1px — так строки не вылезут за край.
export function useFitRows(elRef, { min = 36, max = 48 } = {}) {
  const fit = reactive({
    count: 10,
    rowH: min,
    fills: true, // false — строки упёрлись в max и до края не дотягиваются
    full: n => n >= fit.count && fit.fills,
  })

  function measure() {
    const el = elRef.value
    if (!el?.clientHeight) return // не разложен: display:none или jsdom
    const avail = el.clientHeight - (el.querySelector('thead')?.offsetHeight ?? 0) - 1
    fit.count = Math.max(1, Math.floor(avail / min))
    fit.rowH = Math.max(min, Math.min(max, avail / fit.count))
    fit.fills = avail / fit.count <= max
  }

  let ro
  // элемент может появиться позже монтирования (под v-if) — следим за самим ref
  onMounted(() => {
    if (typeof ResizeObserver === 'undefined') return // jsdom
    ro = new ResizeObserver(measure)
    watch(elRef, (el, old) => {
      if (old) ro.unobserve(old)
      if (el) { ro.observe(el); measure() }
    }, { immediate: true, flush: 'post' })
  })
  // шапка появляется вместе с первыми данными и отъедает высоту
  onUpdated(measure)
  onBeforeUnmount(() => ro?.disconnect())

  return fit
}
