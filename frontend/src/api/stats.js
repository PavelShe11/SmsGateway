import client from './client'

/**
 * GET /dashboard/counters/outgoing — плитки исходящих SMS за период (24h, 7d, 30d, all).
 */
export const getOutgoingCounters = (period = '24h', { signal } = {}) =>
  client.get('/dashboard/counters/outgoing', { params: { period }, signal }).then(r => r.data)

/** GET /dashboard/counters/incoming — сколько входящих SMS получено за период */
export const getIncomingCounters = (period = '24h', { signal } = {}) =>
  client.get('/dashboard/counters/incoming', { params: { period }, signal }).then(r => r.data)

/** GET /dashboard/devices — сводка устройств и телефоны в порядке дашборда */
export const getDashboardDevices = () =>
  client.get('/dashboard/devices').then(r => r.data)
