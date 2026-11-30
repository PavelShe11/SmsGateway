import { createServer, request as httpRequest } from 'node:http'
import { request as httpsRequest } from 'node:https'
import { once } from 'node:events'
import { randomUUID } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { observe } from './observations.js'
import { STATUS_META } from '../src/tokens.js'

const origin = process.env.CONTRACT_PANEL_ORIGIN
const session = process.env.CONTRACT_PANEL_SESSION

// Chromium can keep an already opened EventSource alive in offline mode.
async function browserProxy(target) {
  const streams = new Set()
  const server = createServer((req, res) => {
    const url = new URL(req.url, target)
    const forward = url.protocol === 'https:' ? httpsRequest : httpRequest
    const upstream = forward(url, {
      method: req.method, headers: { ...req.headers, host: url.host },
    }, response => {
      res.writeHead(response.statusCode, response.headers)
      response.pipe(res)
    })
    upstream.on('error', () => res.destroy())
    if (url.pathname === '/api/events') streams.add(res)
    res.on('close', () => { streams.delete(res); upstream.destroy() })
    req.pipe(upstream)
  })
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  return {
    url: 'http://127.0.0.1:' + server.address().port,
    disconnect: () => { for (const stream of streams) stream.destroy() },
    close: () => { server.closeAllConnections(); server.close() },
  }
}

test.use({ baseURL: origin, serviceWorkers: 'block' })

test.beforeEach(() => {
  expect(origin, 'Set CONTRACT_PANEL_ORIGIN to the isolated panel origin').toBeTruthy()
})

test('panel.sse.open.anonymous', async ({ request }) => {
  const response = await request.get('/api/events', { timeout: 5000 })
  observe('panel.sse.open.anonymous', 'GET /events without cookie', 401, response.status())
})

test('panel.sse.open.connected, panel.sse.sms, panel.sse.resync', async ({ page, context, playwright }) => {
  expect(session, 'Set CONTRACT_PANEL_SESSION for an isolated test account without active devices').toBeTruthy()
  const proxy = await browserProxy(origin)
  await context.addCookies([{ name: 'session', value: session, url: proxy.url }])
  await context.addInitScript(() => localStorage.setItem('user_email', 'sse@example.test'))
  const api = await playwright.request.newContext({ baseURL: origin, extraHTTPHeaders: { Cookie: 'session=' + session } })
  const cdp = await context.newCDPSession(page)
  await cdp.send('Network.enable')
  const stream = () => page.waitForResponse(r => new URL(r.url()).pathname === '/api/events'
    && r.headers()['content-type']?.startsWith('text/event-stream'))
  const message = 'contract-' + randomUUID()
  let id
  try {
    const opened = stream()
    await page.goto(proxy.url + '/sms', { waitUntil: 'domcontentloaded' })
    observe('panel.sse.open.connected', 'Open authenticated SSE stream', 200, (await opened).status())
    let smsEvent
    cdp.on('Network.eventSourceMessageReceived', frame => {
      if (frame.eventName === 'sms') smsEvent = frame.data
    })
    const created = await api.post('/api/sms/send', { data: { correspondent_phone_number: '+12025550123', message } })
    expect(created.status()).toBe(201)
    id = (await created.json()).id
    expect(id).toBeTruthy()
    const row = page.getByRole('row').filter({ hasText: message })
    await expect.poll(() => smsEvent).toBeDefined()
    expect(JSON.parse(smsEvent)).toEqual(expect.any(Object))
    await expect(row).toContainText(STATUS_META.pending.label)
    observe('panel.sse.sms', 'Consume SMS event and render pending row', true, true)
    await context.setOffline(true)
    proxy.disconnect()
    const canceled = await api.patch('/api/sms/' + id, { data: { status: 'canceled' } })
    expect(canceled.status()).toBe(204)
    const reopened = stream()
    await context.setOffline(false)
    expect((await reopened).status()).toBe(200)
    await expect(row).toContainText(STATUS_META.canceled.label)
    observe('panel.sse.resync', 'Reconnect SSE and reread canceled SMS', true, true)
  } finally {
    if (id) await api.delete('/api/sms/' + id)
    await api.dispose()
    proxy.close()
  }
})
