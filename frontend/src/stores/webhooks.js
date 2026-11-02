import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getWebhooks, toggleWebhook, deleteWebhook, updateWebhookEvents } from '../api/webhooks'

export const WEBHOOK_LIMIT = 10

export const WEBHOOK_EVENTS = [
  { id: 'sms:created',     label: 'Исходящее SMS создано',       group: 'sms' },
  { id: 'sms:status',      label: 'Статус SMS изменён',          group: 'sms' },
  { id: 'sms:deleted',     label: 'SMS удалено',                 group: 'sms' },
  { id: 'sms:received',    label: 'Входящее SMS',                group: 'sms' },
  { id: 'device:register', label: 'Устройство зарегистрировано', group: 'device' },
  { id: 'device:info_updated', label: 'Данные устройства обновлены', group: 'device' },
  { id: 'device:deleted', label: 'Устройство удалено', group: 'device' },
]

export const useWebhooksStore = defineStore('webhooks', () => {
  const hooks = ref([])
  const loading = ref(false)
  const error = ref(null)

  async function fetchHooks() {
    loading.value = true
    error.value = null
    try {
      hooks.value = await getWebhooks()
    } catch (e) {
      error.value = e.response?.data?.error || 'Failed to load webhooks'
    } finally {
      loading.value = false
    }
  }

  async function updateEvents(id, events) {
    const updated = await updateWebhookEvents(id, events)
    const index = hooks.value.findIndex(h => h.id === id)
    if (index !== -1) hooks.value[index] = updated
    return updated
  }

  async function toggle(id, is_active) {
    await toggleWebhook(id, is_active)
    const h = hooks.value.find(h => h.id === id)
    if (h) h.is_active = is_active
  }

  async function remove(id) {
    await deleteWebhook(id)
    hooks.value = hooks.value.filter(h => h.id !== id)
  }

  function reset() {
    hooks.value = []
    loading.value = false
    error.value = null
  }

  return { hooks, loading, error, fetchHooks, updateEvents, toggle, remove, reset }
})
