import client from './client'

export const sendCode = (email) =>
  client.post('/auth/send-code', { email })

export const verifyCode = (email, code) =>
  client.post('/auth/verify-code', { email, code })

export const logout = () =>
  client.post('/auth/logout')
