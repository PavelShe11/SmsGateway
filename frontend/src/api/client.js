import axios from 'axios'

const client = axios.create({
  baseURL: globalThis.__ENV__?.VITE_API_BASE_URL || import.meta.env.VITE_API_BASE_URL || '/api',
  withCredentials: true,
  headers: {
    'Content-Type': 'application/json',
  },
})

export default client
