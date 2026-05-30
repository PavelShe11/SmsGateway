import axios from 'axios'

const client = axios.create({
  baseURL: import.meta.env.API_URL || globalThis.__ENV__?.API_URL || '/api',
  withCredentials: true,
  headers: {
    'Content-Type': 'application/json',
  },
})

export default client
