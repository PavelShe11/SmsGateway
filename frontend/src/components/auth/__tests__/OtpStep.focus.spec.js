import { afterEach, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import OtpStep from '../OtpStep.vue'

let wrapper

afterEach(() => {
  wrapper?.unmount()
  vi.restoreAllMocks()
})

it('keeps one input and never transfers focus while editing the code', async () => {
  const focus = vi.spyOn(HTMLInputElement.prototype, 'focus')
  wrapper = mount(OtpStep, {
    global: { stubs: { BaseButton: true, HkButton: true, AppIcon: true } },
  })
  expect(wrapper.findAll('input')).toHaveLength(1)
  expect(focus).toHaveBeenCalledExactlyOnceWith({ preventScroll: true })
  const input = wrapper.get('input')
  focus.mockClear()

  for (const value of ['1', '12', '123', '12', '', '123456']) {
    await input.setValue(value)
    expect(wrapper.get('[aria-hidden="true"]').text()).toBe(value)
  }
  await input.trigger('keydown', { key: 'Enter' })
  expect(wrapper.emitted('submit')).toEqual([['123456']])
  expect(focus).not.toHaveBeenCalled()
})

it('normalizes pasted or autofilled text and refuses incomplete codes', async () => {
  wrapper = mount(OtpStep, {
    global: { stubs: { BaseButton: true, HkButton: true, AppIcon: true } },
  })
  const input = wrapper.get('input')
  await input.setValue('12-x3')
  expect(input.element.value).toBe('123')
  await input.trigger('keydown', { key: 'Enter' })
  expect(wrapper.emitted('submit')).toBeUndefined()

  await input.setValue('123 4567')
  expect(input.element.value).toBe('123456')
  await input.trigger('keydown', { key: 'Enter' })
  expect(wrapper.emitted('submit')).toEqual([['123456']])
})

it('shows the caret in the selected cell without moving DOM focus', async () => {
  wrapper = mount(OtpStep, {
    global: { stubs: { BaseButton: true, HkButton: true, AppIcon: true } },
  })
  const input = wrapper.get('input')
  await input.trigger('focus')
  await input.setValue('12')
  const cells = wrapper.findAll('.otp-digit')
  expect(cells[2].classes()).toContain('otp-caret')
  input.element.setSelectionRange(1, 1)
  await input.trigger('select')
  expect(cells[1].classes()).toContain('otp-caret')
  expect(wrapper.findAll('.otp-caret')).toHaveLength(1)
  await input.trigger('blur')
  expect(wrapper.findAll('.otp-caret')).toHaveLength(0)
})
