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

export default client
