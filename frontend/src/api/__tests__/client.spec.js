import { describe, it, expect, beforeEach } from 'vitest'
import client, { serverUnreachable, isUnreachable } from '../client'

// Адаптер подменяет сеть: запрос проходит через настоящие перехватчики клиента.
const respond = (status) => (config) =>
  status >= 200 && status < 300
    ? Promise.resolve({ data: {}, status, statusText: '', headers: {}, config })
    : Promise.reject(Object.assign(new Error(`status ${status}`), { config, response: { status, data: {}, headers: {} } }))
const networkError = (config) => Promise.reject(Object.assign(new Error('Network Error'), { config }))

describe('api/client — признак «сервер недоступен»', () => {
  beforeEach(() => { serverUnreachable.value = false })

  it('isUnreachable: сетевая ошибка и 502–504 — да, ответы backend — нет', () => {
    expect(isUnreachable({})).toBe(true)
    for (const status of [502, 503, 504]) expect(isUnreachable({ response: { status } })).toBe(true)
    for (const status of [401, 404, 500]) expect(isUnreachable({ response: { status } })).toBe(false)
  })

  it('поднимает флаг на сетевой ошибке и на 503', async () => {
    await expect(client.get('/x', { adapter: networkError })).rejects.toThrow()
    expect(serverUnreachable.value).toBe(true)

    serverUnreachable.value = false
    await expect(client.get('/x', { adapter: respond(503) })).rejects.toThrow()
    expect(serverUnreachable.value).toBe(true)
  })

  it('снимает флаг на любом ответе backend, включая ошибку', async () => {
    serverUnreachable.value = true
    await expect(client.get('/x', { adapter: respond(401) })).rejects.toThrow()
    expect(serverUnreachable.value).toBe(false)

    serverUnreachable.value = true
    await client.get('/x', { adapter: respond(200) })
    expect(serverUnreachable.value).toBe(false)
  })
})
