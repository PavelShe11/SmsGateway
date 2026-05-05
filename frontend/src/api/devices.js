// frontend/src/api/devices.js
import client from './client'

/** @returns {Promise<DeviceItem[]>} */
export const getDevices = () =>
  client.get('/devices').then(r => r.data)

/** @returns {Promise<DeviceItem>} */
export const getDevice = (device_id) =>
  client.post('/devices/get', { device_id }).then(r => r.data)

/** @returns {Promise<{code: string, expires_at: number}>} */
export const generateBindingCode = () =>
  client.post('/devices/binding-code').then(r => r.data)

/**
 * @param {{ device_id: string, is_active?: boolean, to_sim?: number, sms_delay?: number }} payload
 */
export const editDevice = (payload) =>
  client.post('/devices/edit', payload)

/** @param {string} device_id */
export const deleteDevice = (device_id) =>
  client.post('/devices/del', { device_id })
