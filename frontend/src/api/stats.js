import client from './client'

export const getStats = (period = '24h') =>
  client.get('/stats', { params: { period } }).then(r => r.data)
