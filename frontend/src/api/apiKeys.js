import client from './client'

export const getApiKeys = () =>
  client.get('/api-keys').then(r => r.data)

export const createApiKey = (name) =>
  client.post('/api-keys', { name }).then(r => r.data)

export const toggleApiKey = (id, is_active) =>
  client.patch(`/api-keys/${id}`, { is_active })

export const deleteApiKey = (id) =>
  client.delete(`/api-keys/${id}`)
