import client from './client'

/** GET /sms — список SMS с пагинацией и фильтрами */
export const getSms = (params, signal) =>
  client.get('/sms', { params, signal }).then(r => r.data)

/** GET /sms/{sms_id} — сообщение по идентификатору */
export const getSmsById = (id) => client.get(`/sms/${encodeURIComponent(id)}`).then(r => r.data)

/** GET /sms/counters — счётчики по статусам при тех же фильтрах, кроме статуса и пагинации */
export const getSmsCounters = (params, signal) =>
  client.get('/sms/counters', { params, signal }).then(r => r.data)

/** POST /sms/send — отправка SMS */
export const sendSms = (payload) =>
  client.post('/sms/send', payload).then(r => r.data)

/** DELETE /sms/{sms_id} — удаление SMS */
export const deleteSms = (sms_id) =>
  client.delete(`/sms/${sms_id}`)

/** PATCH /sms/{sms_id} — обновление статуса; для отмены передаётся status: 'canceled' */
export const updateSmsStatus = (sms_id, status) =>
  client.patch(`/sms/${sms_id}`, { status })

/** Алиас: отмена pending-сообщения */
export const cancelSms = (sms_id) => updateSmsStatus(sms_id, 'canceled')
