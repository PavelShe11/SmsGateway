import { afterEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick } from 'vue'
import { useStoredNumber } from '../useStoredNumber'

afterEach(() => vi.unstubAllGlobals())

describe('useStoredNumber', () => {
  it('сохраняет и восстанавливает оба размера после повторного создания', async () => {
    const saved = new Map()
    vi.stubGlobal('localStorage', { getItem: key => saved.get(key) ?? null, setItem: (key, value) => saved.set(key, value) })
    for (const [key, fallback, min, max, next] of [
      ['layout.sidebarWidth', 220, 180, 360, 280],
      ['layout.dashboardSmsWidth', 100 * 2 / 3, 30, 80, 55],
    ]) {
      const scope = effectScope()
      const value = scope.run(() => useStoredNumber(key, fallback, min, max))
      expect(value.value).toBe(fallback)
      value.value = next
      await nextTick()
      scope.stop()
      const restored = effectScope()
      expect(restored.run(() => useStoredNumber(key, fallback, min, max)).value).toBe(next)
      restored.stop()
    }
  })

  it.each([[null, 220], ['', 220], ['bad', 220], ['Infinity', 220], ['100', 180], ['999', 360]])('проверяет сохранённое значение %s', (saved, expected) => {
    vi.stubGlobal('localStorage', { getItem: () => saved })
    const scope = effectScope()
    expect(scope.run(() => useStoredNumber('width', 220, 180, 360)).value).toBe(expected)
    scope.stop()
  })

  it('работает при запрете доступа к хранилищу', async () => {
    vi.stubGlobal('localStorage', { getItem: () => { throw new Error('denied') }, setItem: () => { throw new Error('denied') } })
    const scope = effectScope()
    const value = scope.run(() => useStoredNumber('width', 220, 180, 360))
    expect(value.value).toBe(220)
    value.value = 300
    await nextTick()
    expect(value.value).toBe(300)
    scope.stop()
  })
})
