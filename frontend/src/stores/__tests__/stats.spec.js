import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../../api/stats', () => ({
  getOutgoingCounters: vi.fn(), getIncomingCounters: vi.fn(), getDashboardDevices: vi.fn(),
}))

import { getOutgoingCounters, getIncomingCounters, getDashboardDevices } from '../../api/stats'
import { useStatsStore } from '../stats'

describe('stats store — части дашборда', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    vi.resetAllMocks()
    getOutgoingCounters.mockResolvedValue({ outgoing: {} })
    getIncomingCounters.mockResolvedValue({ incoming: 1 })
  })

  it('смена периода перечитывает исходящие и входящие отдельными запросами, но не устройства', async () => {
    const stats = useStatsStore()

    await stats.setPeriod('7d')

    expect(getOutgoingCounters).toHaveBeenCalledWith('7d', { signal: expect.any(AbortSignal) })
    expect(getIncomingCounters).toHaveBeenCalledWith('7d', { signal: expect.any(AbortSignal) })
    expect(getDashboardDevices).not.toHaveBeenCalled()
  })

  it('fetchDevices передаёт devicesLimit и кладёт summary', async () => {
    getDashboardDevices.mockResolvedValue({ summary: { online: 2 }, list: [] })
    const stats = useStatsStore()
    stats.devicesLimit = 7

    await stats.fetchDevices()

    expect(getDashboardDevices).toHaveBeenCalledWith(7)
    expect(stats.summary).toEqual({ online: 2 })
  })

  it('ошибка одной части не мешает другой', async () => {
    getOutgoingCounters.mockRejectedValue(new Error('boom'))
    const stats = useStatsStore()

    await expect(stats.setPeriod('7d')).rejects.toThrow('boom')
    expect(stats.incoming).toEqual({ incoming: 1 })
  })

  it('отбрасывает ответ, который обогнал более новый запрос', async () => {
    let resolveOld
    getIncomingCounters
      .mockReturnValueOnce(new Promise(r => { resolveOld = r }))
      .mockResolvedValueOnce({ incoming: 7 })
    const stats = useStatsStore()

    const old = stats.setPeriod('24h') // ответ задержится
    await stats.setPeriod('7d')        // ответ пришёл первым
    resolveOld({ incoming: 24 })
    await old

    expect(stats.incoming).toEqual({ incoming: 7 })
  })

  it('отменяет предыдущие запросы, когда выбран другой период', async () => {
    getOutgoingCounters.mockReturnValue(new Promise(() => {}))
    getIncomingCounters.mockReturnValue(new Promise(() => {}))
    const stats = useStatsStore()

    stats.setPeriod('24h')
    const outSignal = getOutgoingCounters.mock.calls[0][1].signal
    const inSignal = getIncomingCounters.mock.calls[0][1].signal
    stats.setPeriod('7d')

    expect(outSignal.aborted).toBe(true)
    expect(inSignal.aborted).toBe(true)
    expect(getOutgoingCounters.mock.calls[1][1].signal.aborted).toBe(false)
  })

  it('отменённый запрос не бросает ошибку и не трогает данные', async () => {
    const { CanceledError } = await import('axios')
    getOutgoingCounters.mockRejectedValueOnce(new CanceledError())
    const stats = useStatsStore()

    await expect(stats.fetchOutgoing()).resolves.toBeUndefined()
    expect(stats.outgoing).toBeNull()
  })

  // Скелетон — только для смены периода и только если сервер не ответил за 150 мс; у каждой части свой.
  describe('скелетон плиток', () => {
    beforeEach(() => vi.useFakeTimers())
    afterEach(() => vi.useRealTimers())

    it('у каждой части включается сам и гаснет с её ответом', async () => {
      let resolveOut
      getOutgoingCounters.mockReturnValueOnce(new Promise(r => { resolveOut = r }))
      const stats = useStatsStore()

      const p = stats.setPeriod('7d')
      expect(stats.outgoingSkeleton).toBe(false) // быстрый ответ скелетона не видит
      vi.advanceTimersByTime(150)
      expect(stats.outgoingSkeleton).toBe(true)
      await vi.advanceTimersByTimeAsync(0)
      expect(stats.incomingSkeleton).toBe(false) // входящие уже ответили

      resolveOut({ outgoing: {} })
      await p
      expect(stats.outgoingSkeleton).toBe(false)
    })

    it('не включается при обновлении по SSE', async () => {
      getOutgoingCounters.mockReturnValueOnce(new Promise(() => {}))
      const stats = useStatsStore()

      stats.fetchOutgoing()
      vi.advanceTimersByTime(1000)

      expect(stats.outgoingSkeleton).toBe(false)
    })
  })
})
