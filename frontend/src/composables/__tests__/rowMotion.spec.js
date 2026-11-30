import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h, ref, nextTick, withDirectives } from 'vue'
import { mount } from '@vue/test-utils'
import { useRowMotion, pinRow, vFlash } from '../rowMotion'

// Часы подменяем: useRowMotion не анимирует секунду после первой порции данных.
let now
beforeEach(() => { now = 0; vi.spyOn(performance, 'now').mockImplementation(() => now) })
afterEach(() => vi.restoreAllMocks())

// Хозяин читает motion.value прямо в render, как шаблон вьюхи: так css считается
// до onUpdated, то есть против списка предыдущего кадра.
function render(ids) {
  const seen = { css: null, moveClass: null }
  mount(defineComponent({
    setup() {
      const motion = useRowMotion(() => ids.value)
      return () => { seen.css = motion.value.css; seen.moveClass = motion.value.moveClass; return h('div') }
    },
  }))
  return seen
}

describe('useRowMotion', () => {
  it('первая загрузка списка не анимируется', () => {
    expect(render(ref([1, 2, 3])).css).toBe(false)
  })

  it('новая строка сверху при уцелевших остальных — анимируется', async () => {
    const ids = ref([1, 2, 3])
    const seen = render(ids)
    now = 2000
    ids.value = [4, 1, 2]
    await nextTick()
    expect(seen.css).toBe(true)
    expect(seen.moveClass).toBe('az-row-move')
  })

  it('смена страницы (общих строк нет) не анимируется', async () => {
    const ids = ref([1, 2, 3])
    const seen = render(ids)
    ids.value = [7, 8, 9]
    await nextTick()
    expect(seen.css).toBe(false)
  })

  it('массовая смена списка (фильтр, поиск, вкладка) не анимируется, даже если часть строк уцелела', async () => {
    const ids = ref([1, 2, 3, 4, 5, 6, 7, 8, 9])
    const seen = render(ids)
    now = 2000
    ids.value = [1, 2, 3, 10, 11, 12, 13, 14, 15] // шесть строк ушли, шесть пришли
    await nextTick()
    expect(seen.css).toBe(false)
    expect(seen.moveClass).not.toBe('az-row-move')
  })

  it('сужение списка до пары строк (фильтр) не анимируется', async () => {
    const ids = ref([1, 2, 3, 4, 5, 6, 7, 8, 9])
    const seen = render(ids)
    now = 2000
    ids.value = [1, 2]
    await nextTick()
    expect(seen.css).toBe(false)
  })

  it('пара новых строк разом (живое обновление) по-прежнему анимируется', async () => {
    const ids = ref([1, 2, 3, 4, 5, 6, 7, 8, 9])
    const seen = render(ids)
    now = 2000
    ids.value = [20, 21, 1, 2, 3, 4, 5, 6, 7] // две вошли сверху, две вытеснены снизу
    await nextTick()
    expect(seen.css).toBe(true)
  })

  it('когда не анимируется, сдвиг соседей (FLIP) тоже выключен: он есть и при css=false', async () => {
    const ids = ref([1, 2, 3])
    const seen = render(ids)
    ids.value = [1, 2] // внутри секунды после первой порции
    await nextTick()
    expect(seen.css).toBe(false)
    expect(seen.moveClass).toBeTruthy() // пустой moveClass Vue подменит на az-row-move
    expect(seen.moveClass).not.toBe('az-row-move') // несуществующий класс: у Vue нечего анимировать
  })

  it('после смены страницы очередное добавление снова анимируется', async () => {
    const ids = ref([1, 2, 3])
    const seen = render(ids)
    ids.value = [7, 8, 9]
    await nextTick()
    now = 2000
    ids.value = [10, 7, 8]
    await nextTick()
    expect(seen.css).toBe(true)
  })

  it('секунду после первой порции не анимируется: страница подгоняет число строк под высоту', async () => {
    const ids = ref([1, 2, 3, 4, 5, 6, 7, 8, 9, 10])
    const seen = render(ids)
    now = 300
    ids.value = [1, 2, 3, 4, 5, 6, 7, 8] // шапка отъела высоту, две строки лишние
    await nextTick()
    expect(seen.css).toBe(false)

    now = 1500
    ids.value = [20, 1, 2, 3, 4, 5, 6, 7]
    await nextTick()
    expect(seen.css).toBe(true)
  })

  it('отдаёт имя перехода и хук закрепления уходящей строки', () => {
    const ids = ref([1])
    let motion
    mount(defineComponent({
      setup() { motion = useRowMotion(() => ids.value); return () => h('div') },
    }))
    expect(motion.value.name).toBe('az-row')
    expect(motion.value.onBeforeLeave).toBe(pinRow)
  })
})

describe('pinRow', () => {
  const sized = (tag, props) => Object.defineProperties(document.createElement(tag),
    Object.fromEntries(Object.entries(props).map(([k, value]) => [k, { value }])))

  it('фиксирует место строки и ширины ячеек до выхода из потока', () => {
    const tr = sized('tr', { offsetTop: 72 })
    tr.append(sized('td', { offsetWidth: 120 }), sized('td', { offsetWidth: 380 }), sized('td', { offsetWidth: 90 }))

    pinRow(tr)

    expect(tr.style.top).toBe('72px')
    expect([...tr.cells].slice(0, 2).map(c => c.style.width)).toEqual(['120px', '380px'])
  })

  it('последнюю ячейку не фиксирует: она добирает остаток, и сумма округлённых ширин не вылезает за таблицу', () => {
    const tr = sized('tr', { offsetTop: 0 })
    tr.append(sized('td', { offsetWidth: 120 }), sized('td', { offsetWidth: 90 }))

    pinRow(tr)

    expect(tr.cells[1].style.width).toBe('')
  })
})

describe('vFlash', () => {
  const Row = defineComponent({
    props: { text: String, tick: Number, sig: String },
    setup: props => () => withDirectives(
      h('tr', { 'data-tick': props.tick }, [h('td', props.text)]),
      [[vFlash, props.sig]],
    ),
  })

  it('не мигает при появлении строки и при перерисовке без смены текста', async () => {
    const wrapper = mount(Row, { props: { text: 'sent', tick: 0 } })
    expect(wrapper.classes()).not.toContain('az-flash')

    await wrapper.setProps({ tick: 1 }) // hover, выделение, повторный fetch с теми же данными
    expect(wrapper.classes()).not.toContain('az-flash')
  })

  it('мигает, когда видимый текст строки сменился', async () => {
    const wrapper = mount(Row, { props: { text: 'sent', tick: 0 } })

    await wrapper.setProps({ text: 'delivered' })
    expect(wrapper.classes()).toContain('az-flash')
  })

  it('с явной подписью сравнивает её, а не текст: «5 мин назад» не должно мигать само', async () => {
    const wrapper = mount(Row, { props: { text: '5 мин назад', sig: 'hook-1:200' } })

    await wrapper.setProps({ text: '6 мин назад' }) // текст ушёл по времени, данные те же
    expect(wrapper.classes()).not.toContain('az-flash')

    await wrapper.setProps({ sig: 'hook-1:500' }) // реальная смена
    expect(wrapper.classes()).toContain('az-flash')
  })

  it('мигает снова на каждую следующую смену', async () => {
    const wrapper = mount(Row, { props: { text: 'pending', tick: 0 } })
    await wrapper.setProps({ text: 'sent' })
    wrapper.element.classList.remove('az-flash') // анимация отыграла

    await wrapper.setProps({ text: 'delivered' })
    expect(wrapper.classes()).toContain('az-flash')
  })
})
