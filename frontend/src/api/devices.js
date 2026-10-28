import client from './client'

/** GET /devices — список устройств */
export const getDevices = () =>
  client.get('/devices').then(r => r.data)

/** GET /devices?page&page_size&status&search — страница таблицы устройств и счётчики вкладок */
export const getDevicesPage = (params, signal) =>
  client.get('/devices', { params, signal }).then(r => r.data)

/** GET /devices/{device_id} — информация об устройстве */
export const getDevice = (device_id) =>
  client.get(`/devices/${device_id}`).then(r => r.data)

/** POST /devices/connect-link — создание ссылки для подключения устройства */
export const createConnectLink = () =>
  client.post('/devices/connect-link').then(r => r.data)

/** GET /devices/connect-link/{session_id} — статус сессии привязки: { status: 'pending'|'bound', device_id? } */
export const getConnectLinkStatus = (session_id) =>
  client.get(`/devices/connect-link/${session_id}`).then(r => r.data)

/**
 * PATCH /devices/{device_id} — изменение настроек устройства
 * @param {{ device_id: string, is_active?: boolean, default_sim_id?: string, name?: string, queue_capacity?: number, balancer_weight?: number }} payload
 */
export const editDevice = ({ device_id, ...patch }) =>
  client.patch(`/devices/${device_id}`, patch)

/** POST /devices/{device_id}/unbind — отвязать устройство от аккаунта */
export const unbindDevice = (device_id) =>
  client.post(`/devices/${device_id}/unbind`)

/** POST /devices/{device_id}/reconnect — переподключение агента */
export const reconnectDevice = (device_id) =>
  client.post(`/devices/${device_id}/reconnect`)
