import { afterEach, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import JbModal from '../JbModal.vue'

vi.mock('../../../composables/hotkeys', () => ({ useEscLayer: vi.fn() }))

let wrapper
let drawer

afterEach(() => {
  wrapper?.unmount()
  drawer?.remove()
})

it('renders outside a transformed drawer and preserves closing behavior', async () => {
  drawer = document.createElement('div')
  drawer.style.transform = 'translateX(0)'
  document.body.append(drawer)
  wrapper = mount(JbModal, {
    attachTo: drawer,
    props: { open: true, title: 'Выйти из системы?' },
    global: { stubs: { AppIcon: true, KeyHint: true } },
  })
  const card = document.body.querySelector('[data-hk-layer="modal"]')
  const overlay = card.parentElement
  expect(overlay.parentElement).toBe(document.body)
  expect(drawer.contains(card)).toBe(false)
  expect(overlay.style.position).toBe('fixed')
  expect(overlay.style.alignItems).toBe('center')
  expect(overlay.style.justifyContent).toBe('center')
  expect(Number(overlay.style.zIndex)).toBeGreaterThan(91)

  card.click()
  expect(wrapper.emitted('close')).toBeUndefined()
  overlay.click()
  expect(wrapper.emitted('close')).toHaveLength(1)
  await wrapper.setProps({ open: false })
  expect(document.body.querySelector('[data-hk-layer="modal"]')).toBeNull()
})
