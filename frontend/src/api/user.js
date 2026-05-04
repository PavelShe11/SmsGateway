import client from './client'

// GET /devices — доступен только авторизованным, используем как health-check сессии
export const checkSession = () =>
  client.get('/devices')
