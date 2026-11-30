import { afterEach, describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import AuthView from '../AuthView.vue'

vi.mock('vue-router', () => ({ useRouter: () => ({ push: vi.fn() }) }))
vi.mock('../../stores/auth', () => ({ useAuthStore: () => ({ email: '', loading: false }) }))

let wrapper
const mountView = () => mount(AuthView, {
  global: { stubs: { EmailStep: true, OtpStep: true, AppLogo: true, ToastHost: true } },
})

afterEach(() => {
  wrapper?.unmount()
  vi.unstubAllGlobals()
})

describe('AuthView visible viewport', () => {
  it('follows keyboard resize and viewport scrolling, then removes listeners', async () => {
    const viewport = Object.assign(new EventTarget(), { height: 800, offsetTop: 0 })
    const remove = vi.spyOn(viewport, 'removeEventListener')
    vi.stubGlobal('visualViewport', viewport)
    wrapper = mountView()
    const surface = wrapper.get('.auth-viewport')
    expect(surface.attributes('style')).toContain('--auth-height: 800px')

    viewport.height = 430
    viewport.dispatchEvent(new Event('resize'))
    await wrapper.vm.$nextTick()
    expect(surface.attributes('style')).toContain('--auth-height: 430px')

    viewport.offsetTop = 60
    viewport.dispatchEvent(new Event('scroll'))
    await wrapper.vm.$nextTick()
    expect(surface.attributes('style')).toContain('--auth-top: 60px')

    wrapper.unmount()
    expect(remove).toHaveBeenCalledWith('resize', expect.any(Function))
    expect(remove).toHaveBeenCalledWith('scroll', expect.any(Function))
  })

  it('uses window height when VisualViewport is unavailable', async () => {
    vi.stubGlobal('visualViewport', undefined)
    vi.stubGlobal('innerHeight', 600)
    wrapper = mountView()
    expect(wrapper.get('.auth-viewport').attributes('style')).toContain('--auth-height: 600px')
    window.innerHeight = 400
    window.dispatchEvent(new Event('resize'))
    await wrapper.vm.$nextTick()
    expect(wrapper.get('.auth-viewport').attributes('style')).toContain('--auth-height: 400px')
  })
})
