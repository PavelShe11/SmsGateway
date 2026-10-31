import { computed, onMounted, onUpdated } from 'vue'

// Анимация строк таблиц: появление, уход и смена содержимого (стили — .az-row-* и .az-flash в style.css).
// Во вьюхе: <TransitionGroup tag="tbody" v-bind="rowMotion"> и v-flash на <tr v-for>.

// Уходящую строку выводим из потока: соседи сразу смыкаются (сдвиг делает move-класс TransitionGroup),
// а она гаснет на прежнем месте. Положение и ширины ячеек снимаем до того, как .az-row-leave-active
// сделает её absolute: вне таблицы ячейки сжались бы по содержимому. Ширину строки задаёт CSS (100%
// таблицы), а последняя ячейка остаётся auto и добирает остаток: сумма округлённых offsetWidth
// иначе вылезла бы за край на пиксель, и у контейнера с overflow-x появился бы скролл.
export function pinRow(el) {
  const cells = el.cells ? Array.from(el.cells) : []
  const widths = cells.map(c => c.offsetWidth)
  const top = el.offsetTop
  widths.slice(0, -1).forEach((w, i) => { cells[i].style.width = w + 'px' })
  el.style.top = top + 'px'
}

// Строки анимируются, только если часть из них пережила обновление и ушло с пришло не больше
// MAX_CHURN: так выглядит живое обновление (новое SMS, удаление, смена статуса). Смена страницы,
// фильтра, поиска или вкладки подменяет список почти целиком, и поочерёдный уход и появление строк
// читается как зависание: старые гаснут, новые ждут своей очереди. Такая смена просто подменяет список.
// Секунду после первой порции данных тоже тихо: useFitRows, получив шапку, пересчитывает число
// строк, и лишние на глазах исчезали бы сразу после открытия страницы.
// ids() — id строк в порядке показа. motion.value читается в render, до onUpdated, поэтому
// сравнение идёт со списком предыдущего кадра.
const SETTLE_MS = 1000
const MAX_CHURN = 2

export function useRowMotion(ids) {
  let prev = new Set()
  let calmAt = 0
  const sync = () => {
    const cur = ids()
    if (!prev.size && cur.length) calmAt = performance.now() + SETTLE_MS
    prev = new Set(cur)
  }
  onMounted(sync)
  onUpdated(sync)
  return computed(() => {
    // ids() читаем первым: при раннем выходе по времени computed потерял бы зависимость и больше не пересчитывался
    const cur = ids()
    const kept = cur.filter(id => prev.has(id)).length
    const churn = Math.max(cur.length - kept, prev.size - kept)
    const css = kept > 0 && churn <= MAX_CHURN && performance.now() >= calmAt
    // Сдвиг соседей Vue считает независимо от css, поэтому его выключаем классом, которого нет в стилях.
    return { name: 'az-row', css, moveClass: css ? 'az-row-move' : 'az-row-still', onBeforeLeave: pinRow }
  })
}

// Запускает .az-flash (строка проявляется заново), когда в <tr> что-то сменилось. По умолчанию сравнивается видимый текст, а не
// данные: невидимые поля (служебные метки времени) не должны мигать, а hover, выделение и повторный
// fetch с теми же данными текст не меняют. Строке с самообновляющимся текстом («5 мин назад»)
// подпись задают явно: v-flash="JSON.stringify(w)".
const seen = new WeakMap()
const signature = (el, value) => value ?? el.textContent
export const vFlash = {
  mounted: (el, { value }) => seen.set(el, signature(el, value)),
  updated(el, { value }) {
    const sig = signature(el, value)
    if (seen.get(el) === sig) return
    seen.set(el, sig)
    el.classList.remove('az-flash')
    void el.offsetWidth // сброс стиля: иначе идущая анимация не перезапустится
    el.classList.add('az-flash')
  },
}
