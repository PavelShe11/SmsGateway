import client from './client'

export const getWebhooks = () =>
  client.get('/webhooks').then(r => r.data)

export const getWebhookCredentials = (url) =>
  client.post('/webhooks/credentials', { url }).then(r => r.data)

export const verifyWebhook = (url) =>
  client.post('/webhooks/verify', { url }).then(r => r.data)

export const createWebhook = (url, events) =>
  client.post('/webhooks', { url, events }).then(r => r.data)

export const updateWebhookEvents = (id, events) =>
  client.put(`/webhooks/${id}/events`, { events }).then(r => r.data)

export const toggleWebhook = (id, is_active) =>
  client.patch(`/webhooks/${id}`, { is_active })

export const deleteWebhook = (id) =>
  client.delete(`/webhooks/${id}`)
