import { ref } from 'vue'
import axios from 'axios'

export const API_BASE = import.meta.env.API_URL || globalThis.__ENV__?.API_URL || '/api'

const client = axios.create({
  baseURL: API_BASE,
  withCredentials: true,
  headers: {
    'Content-Type': 'application/json',
  },
  paramsSerializer: (params) => {
    const parts = []
    for (const [key, val] of Object.entries(params)) {
      if (Array.isArray(val)) {
        val.forEach(v => parts.push(`${key}=${encodeURIComponent(v)}`))
      } else if (val != null) {
        parts.push(`${key}=${encodeURIComponent(val)}`)
      }
    }
    return parts.join('&')
  },
})

// serverUnreachable — сервер не может ответить: запрос до backend не дошёл, за него ответил
// прокси (502–504) или сам backend сообщил о недоступной БД (503). Остальные ответы,
// включая 401 и 500, флаг снимают.
export const serverUnreachable = ref(false)

export const isUnreachable = (e) => !e.response || [502, 503, 504].includes(e.response.status)

// onUnauthorized — что делать, когда сервер ответил 401 вне входа: сессия истекла или отозвана.
// Регистрирует main.js: стор и роутер сюда не импортируются, иначе получился бы цикл импортов.
let unauthorized = () => {}
export function onUnauthorized(fn) { unauthorized = fn }

client.interceptors.response.use(
  (r) => {
    serverUnreachable.value = false
    return r
  },
  (e) => {
    // Отменённый запрос — не сбой сервера (его отменяет сама панель, см. stores/sms.js).
    if (axios.isCancel(e)) return Promise.reject(e)
    serverUnreachable.value = isUnreachable(e)
    // На /auth/* 401 — ответ на неверный код или уже закрытую сессию, а не её истечение.
    if (e.response?.status === 401 && !e.config?.url?.startsWith('/auth/')) unauthorized()
    return Promise.reject(e)
  },
)

export default client
