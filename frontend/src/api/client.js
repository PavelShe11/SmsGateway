import axios from 'axios'

const client = axios.create({
  baseURL: window.__ENV__?.VITE_API_BASE_URL ?? import.meta.env.VITE_API_BASE_URL,
  withCredentials: true, // обязательно — сессионная cookie httpOnly
  headers: {
    'Content-Type': 'application/json',
  },
})

export default client
