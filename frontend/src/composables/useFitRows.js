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

  // count не должен зависеть от содержимого, иначе каждая его смена — новый запрос страницы, а с ней
  // новое содержимое: пустой список перезапрашивался без конца. Поэтому шапка, которой нет, пока вместо
  // таблицы показан EmptyState, берётся из последнего замера, а горизонтальный скролл (у скелетона
  // бывает, у строк и EmptyState — нет) в count не входит: он отъедает высоту только у строк.
  let headH = 0
  function measure() {
    const el = elRef.value
    if (!el?.clientHeight) return // не разложен: display:none или jsdom
    headH = el.querySelector('thead')?.offsetHeight || headH
    const noBar = el.offsetHeight - 2 * el.clientTop - headH - 1
    const avail = el.clientHeight - headH - 1
    fit.count = Math.max(1, Math.floor(noBar / min))
    fit.rowH = Math.min(max, avail / fit.count)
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
