import client from './client'

/** GET /devices — список устройств */
export const getDevices = () =>
  client.get('/devices').then(r => r.data)

/** GET /devices/{device_id} — информация об устройстве */
export const getDevice = (device_id) =>
  client.get(`/devices/${device_id}`).then(r => r.data)

/** POST /devices/generate-binding-code — генерация кода привязки */
export const generateBindingCode = () =>
  client.post('/devices/generate-binding-code').then(r => r.data)

/**
 * PATCH /devices/{device_id} — изменение настроек устройства
 * @param {{ device_id: string, is_active?: boolean, to_sim?: number, sms_delay?: number }} payload
 */
export const editDevice = ({ device_id, ...patch }) =>
  client.patch(`/devices/${device_id}`, patch)

/** DELETE /devices/{device_id} — удаление устройства */
export const deleteDevice = (device_id) =>
  client.delete(`/devices/${device_id}`)

/** POST /devices/{device_id}/restart — перезапуск агента */
export const restartDevice = (device_id) =>
  client.post(`/devices/${device_id}/restart`)
