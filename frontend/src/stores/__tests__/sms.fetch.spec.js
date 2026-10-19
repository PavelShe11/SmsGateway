import { describe, it, expect, vi, beforeEach } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'

vi.mock('../../api/sms', () => ({ getSms: vi.fn() }))

import { getSms } from '../../api/sms'
import { useSmsStore } from '../sms'

const page = (size) => ({
  sms_list: Array.from({ length: size }, (_, i) => ({ id: `${size}-${i}` })),
  pagination: { total: 100, page: 1, page_size: size },
  counters: {},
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
})
