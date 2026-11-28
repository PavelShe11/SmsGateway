import { defineConfig } from '@playwright/test'

export default defineConfig({
  testMatch: 'sms-events.contract.spec.js',
  timeout: 45_000,
  use: { browserName: 'chromium', channel: process.env.PLAYWRIGHT_CHANNEL },
})
