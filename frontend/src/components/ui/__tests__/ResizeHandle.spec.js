import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import ResizeHandle from '../ResizeHandle.vue'

function setup(percent = false) {
  const parent = document.createElement('div')
  document.body.append(parent)
  const wrapper = mount(ResizeHandle, {
    attachTo: parent,
    props: { modelValue: percent ? 60 : 220, min: percent ? 30 : 180, max: percent ? 80 : 360, label: 'Размер панели', percent },
  })
  const container = wrapper.element.parentElement
  Object.defineProperties(container, { offsetWidth: { value: 500 }, clientWidth: { value: 500 } })
  container.getBoundingClientRect = () => ({ width: 1000 })
  wrapper.element.setPointerCapture = vi.fn()
  wrapper.element.releasePointerCapture = vi.fn()
  Object.defineProperty(wrapper.element, 'offsetWidth', { value: 16 })
  const pointer = (type, fields = {}) => wrapper.element.dispatchEvent(Object.assign(new Event(type), { pointerId: 1, button: 0, clientX: 100, ...fields }))
  return { wrapper, pointer, cleanup: () => { wrapper.unmount(); parent.remove() } }
}

describe('ResizeHandle', () => {
  it('показывает подсветку через 500 мс и сразу убирает при уходе даже с фокусом', async () => {
    vi.useFakeTimers()
    const { wrapper, pointer, cleanup } = setup()
    try {
      await wrapper.trigger('pointerenter')
      await vi.advanceTimersByTimeAsync(499)
      expect(wrapper.classes()).not.toContain('is-highlighted')
      await vi.advanceTimersByTimeAsync(1)
      expect(wrapper.classes()).toContain('is-highlighted')
      wrapper.element.focus()
      await wrapper.trigger('pointerleave')
      expect(wrapper.classes()).not.toContain('is-highlighted')
      await wrapper.trigger('pointerenter')
      await vi.advanceTimersByTimeAsync(100)
      await wrapper.trigger('pointerleave')
      await vi.advanceTimersByTimeAsync(500)
      expect(wrapper.classes()).not.toContain('is-highlighted')
      pointer('pointerdown')
      await wrapper.vm.$nextTick()
      expect(wrapper.classes()).toContain('is-dragging')
      pointer('pointerup')
      await wrapper.vm.$nextTick()
      expect(wrapper.classes()).not.toContain('is-dragging')
      expect(wrapper.classes()).not.toContain('is-highlighted')
    } finally {
      cleanup()
      vi.useRealTimers()
    }
  })

  it('учитывает масштаб приложения и ограничивает ширину', () => {
    const { wrapper, pointer, cleanup } = setup()
    const focus = vi.spyOn(wrapper.element, 'focus')
    pointer('pointerdown')
    expect(focus).not.toHaveBeenCalled()
    pointer('pointermove', { clientX: 180 })
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([260])
    pointer('pointermove', { clientX: 1000 })
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([360])
    pointer('pointermove', { clientX: -1000 })
    expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([180])
    pointer('pointercancel')
    const count = wrapper.emitted('update:modelValue').length
    pointer('pointermove', { clientX: 150 })
    expect(wrapper.emitted('update:modelValue')).toHaveLength(count)
    expect(wrapper.element.releasePointerCapture).toHaveBeenCalledWith(1)
    cleanup()
  })

  it('меняет долю колонки с учётом ширины разделителя', () => {
    const { wrapper, pointer, cleanup } = setup(true)
    pointer('pointerdown')
    pointer('pointermove', { clientX: 196.8 })
    expect(wrapper.emitted('update:modelValue').at(-1)[0]).toBeCloseTo(70)
    pointer('pointerup')
    cleanup()
  })

  it('поддерживает клавиатуру и доступное значение ширины', async () => {
    const { wrapper, cleanup } = setup()
    expect(wrapper.attributes('role')).toBe('separator')
    expect(wrapper.attributes('aria-valuenow')).toBe('220')
    for (const [key, value] of [['ArrowLeft', 210], ['ArrowRight', 230], ['Home', 180], ['End', 360]]) {
      await wrapper.trigger('keydown', { key })
      expect(wrapper.emitted('update:modelValue').at(-1)).toEqual([value])
    }
    cleanup()
  })
})
