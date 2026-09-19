import client from './client'

// GET /devices — доступен только авторизованным, используем как health-check сессии
export const checkSession = () =>
  client.get('/devices')

/** GET /users/me/settings — текущие настройки пользователя */
export const getUserSettings = () =>
  client.get('/users/me/settings')

/** PATCH /users/me/unbind-strategy — стратегия для pending SMS при отвязке устройства/SIM */
export const updateUnbindStrategy = (strategy) =>
  client.patch('/users/me/unbind-strategy', { strategy })

/** PATCH /users/me/balancer-strategy — стратегия распределения SMS по устройствам */
export const updateBalancerStrategy = (strategy) =>
  client.patch('/users/me/balancer-strategy', { strategy })

/** PATCH /users/me/device-defaults — слепок настроек для новых устройств */
export const updateDeviceDefaults = (defaults) =>
  client.patch('/users/me/device-defaults', defaults)

/** PATCH /users/me/hold-degrade-to-reassign — деградация hold, когда якорь ушёл к другому аккаунту */
export const updateHoldDegradeToReassign = (enabled) =>
  client.patch('/users/me/hold-degrade-to-reassign', { enabled })
