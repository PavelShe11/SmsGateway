import { API_BASE } from './client'

// EventSource не умеет кастомных заголовков — только cookie. Панель и так
// аутентифицируется httpOnly-cookie `session`, поэтому sessionAuthMiddleware
// работает без правок. withCredentials нужен потому, что панель и API живут
// на разных origin (CORS с AllowCredentials на бэке уже настроен).
export function openEventStream() {
  return new EventSource(`${API_BASE}/events`, { withCredentials: true })
}
