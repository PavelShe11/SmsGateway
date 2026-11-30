import { describe, it, expect, vi, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../../api/sms', () => ({ getSms: vi.fn(), getSmsCounters: vi.fn() }))

import { getSms, getSmsCounters } from '../../api/sms'
import { useSmsStore } from '../sms'

const page = (size) => ({
  sms_list: Array.from({ length: size }, (_, i) => ({ id: `${size}-${i}` })),
  pagination: { page: 1, page_size: size },
})

describe('sms store — fetchSms', () => {
  beforeEach(() => setActivePinia(createPinia()))

  it('отбрасывает ответ, который обогнал более новый запрос', async () => {
    let resolveOld
    getSms
      .mockReturnValueOnce(new Promise(r => { resolveOld = r }))
      .mockResolvedValueOnce(page(10))
    const sms = useSmsStore()

    const old = sms.fetchSms()   // page_size=12, ответ задержится
    await sms.fetchSms()         // page_size=10, ответ пришёл первым
    resolveOld(page(12))
    await old

    expect(sms.smsList).toHaveLength(10)
    expect(sms.pagination.page_size).toBe(10)
    expect(sms.loading).toBe(false)
  })

  it('смена страницы и вкладки статуса счётчики не перечитывает, а размер выборки берёт из них', async () => {
    getSms.mockResolvedValue(page(10))
    getSmsCounters.mockClear()
    getSmsCounters.mockResolvedValueOnce({ total: 90, sent: 60, send_error: 20, delivery_error: 10 })
    const sms = useSmsStore()

    await sms.reload()
    expect(sms.pagination.total).toBe(90)

    sms.pagination.page = 2
    sms.filters.status = ['send_error', 'delivery_error']
    await sms.fetchSms()

    expect(getSmsCounters).toHaveBeenCalledTimes(1)
    expect(sms.pagination.total).toBe(30)
  })

  it('учитывает received в общей и отфильтрованной пагинации и сбрасывает счётчик', async () => {
    getSms.mockResolvedValue(page(10))
    getSmsCounters.mockResolvedValueOnce({ total: 12, sent: 5, received: 7 })
    const sms = useSmsStore()
    await sms.reload()
    expect(sms.pagination.total).toBe(12)
    sms.filters.status = ['received']
    await sms.fetchSms()
    expect(sms.pagination.total).toBe(7)
    sms.reset()
    expect(sms.counters.received).toBe(0)
  })

  it('новый запрос списка и счётчиков отменяет предыдущий', async () => {
    getSms.mockReset().mockResolvedValue(page(10))
    getSmsCounters.mockReset().mockResolvedValue({})
    const sms = useSmsStore()

    sms.fetchSms(); sms.fetchSms()
    sms.fetchCounters(); sms.fetchCounters()

    expect(getSms.mock.calls[0][1].aborted).toBe(true)
    expect(getSms.mock.calls[1][1].aborted).toBe(false)
    expect(getSmsCounters.mock.calls[0][1].aborted).toBe(true)
    expect(getSmsCounters.mock.calls[1][1].aborted).toBe(false)
  })
})
