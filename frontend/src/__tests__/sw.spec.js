import { describe, it, expect } from 'vitest'
import { readFileSync } from 'node:fs'

// Путь от каталога frontend: vitest запускается из него.
const source = readFileSync('public/sw.js', 'utf8')

// Исполняет sw.js с подставным окружением service worker и возвращает его обработчики.
function loadWorker(fetchImpl) {
  const listeners = {}
  const self = { addEventListener: (type, fn) => { listeners[type] = fn }, skipWaiting() {}, clients: { claim() {} } }
  const caches = { match: async (url) => `cached:${url}` }
  new Function('self', 'caches', 'fetch', source)(self, caches, fetchImpl)
  return listeners
}

// Отдаёт то, чем service worker ответил на запрос; undefined — запрос ушёл в сеть мимо него.
function respond(listeners, mode) {
  let answer
  listeners.fetch({ request: { mode }, respondWith: (p) => { answer = p } })
  return answer
}

describe('sw.js', () => {
  it('отдаёт офлайн-страницу, когда запрос страницы не прошёл', async () => {
    const listeners = loadWorker(() => Promise.reject(new TypeError('Failed to fetch')))
    expect(await respond(listeners, 'navigate')).toBe('cached:/offline.html')
  })

  it('отдаёт офлайн-страницу на 502–504', async () => {
    for (const status of [502, 503, 504]) {
      const listeners = loadWorker(() => Promise.resolve({ status }))
      expect(await respond(listeners, 'navigate')).toBe('cached:/offline.html')
    }
  })

  it('пропускает обычный ответ и не трогает остальные запросы', async () => {
    const page = { status: 200 }
    const listeners = loadWorker(() => Promise.resolve(page))
    expect(await respond(listeners, 'navigate')).toBe(page)
    expect(respond(listeners, 'cors')).toBeUndefined()
  })
})
