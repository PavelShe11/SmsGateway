import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../../api/user', () => ({ checkSession: vi.fn() }))

import { checkSession } from '../../api/user'
import { useAuthStore } from '../auth'

const httpError = (status) => Object.assign(new Error(`status ${status}`), { response: { status } })

describe('auth store — проверка сессии', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    checkSession.mockReset()
    vi.useFakeTimers()
    // В Node 26 глобальный localStorage без --localstorage-file перекрывает jsdom и равен undefined.
    vi.stubGlobal('localStorage', { getItem: () => null })
  })
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('ждёт сервер и не считает пользователя вышедшим, пока тот недоступен', async () => {
    checkSession
      .mockRejectedValueOnce(httpError(503))
      .mockRejectedValueOnce(new Error('Network Error'))
      .mockResolvedValueOnce({})
    const auth = useAuthStore()

    const done = auth.initSession()
    await vi.advanceTimersByTimeAsync(3000)
    expect(auth.sessionReady).toBe(false)

    await vi.advanceTimersByTimeAsync(3000)
    await done
    expect(checkSession).toHaveBeenCalledTimes(3)
    expect(auth.isAuthenticated).toBe(true)
    expect(auth.sessionReady).toBe(true)
  })

  it('по ответу 401 сразу считает пользователя неавторизованным', async () => {
    checkSession.mockRejectedValueOnce(httpError(401))
    const auth = useAuthStore()

    await auth.initSession()

    expect(checkSession).toHaveBeenCalledTimes(1)
    expect(auth.isAuthenticated).toBe(false)
    expect(auth.sessionReady).toBe(true)
  })

  it('на 500 не отправляет на вход, а повторяет проверку с заглушкой', async () => {
    checkSession
      .mockRejectedValueOnce(httpError(500))
      .mockResolvedValueOnce({})
    const auth = useAuthStore()

    const done = auth.initSession()
    await vi.advanceTimersByTimeAsync(0)
    expect(auth.sessionRetrying).toBe(true)
    expect(auth.sessionReady).toBe(false)

    await vi.advanceTimersByTimeAsync(3000)
    await done
    expect(checkSession).toHaveBeenCalledTimes(2)
    expect(auth.isAuthenticated).toBe(true)
  })
})
