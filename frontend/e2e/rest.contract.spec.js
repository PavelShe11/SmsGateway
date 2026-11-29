import { randomUUID } from 'node:crypto'
import { expect, test } from '@playwright/test'
import { observe } from './observations.js'

test('authenticated SMS page loads SMS records through its REST client', async ({ page, context, request }) => {
  const origin = process.env.CONTRACT_PANEL_ORIGIN
  const session = process.env.CONTRACT_PANEL_SESSION
  const message = 'contract-rest-' + randomUUID()
  const headers = { Cookie: 'session=' + session }
  const created = await request.post(origin + '/api/sms/send', {
    headers, data: { message, correspondent_phone_number: '+12025550123' },
  })
  expect(created.status()).toBe(201)
  const { id } = await created.json()
  try {
    await context.addCookies([{ name: 'session', value: session, url: origin }])
    await context.addInitScript(() => localStorage.setItem('user_email', 'rest@example.test'))
    const response = page.waitForResponse(r => new URL(r.url()).pathname === '/api/sms')
    await page.goto(origin + '/sms', { waitUntil: 'domcontentloaded' })
    const status = (await response).status()
    if (status !== 200) observe('panel.sms.get.success', 'GET /sms', 200, status)
    await expect(page.getByRole('row').filter({ hasText: message })).toBeVisible()
    observe('panel.sms.get.success', 'GET /sms and render the seeded row', true, true)
  } finally {
    await request.delete(origin + '/api/sms/' + id, { headers })
  }
})
