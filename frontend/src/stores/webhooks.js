import { uiText } from '../resources/uiText.js'
import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getWebhooks, toggleWebhook, deleteWebhook, updateWebhookEvents } from '../api/webhooks'

export const WEBHOOK_LIMIT = 10

export const WEBHOOK_EVENTS = [
  { id: 'sms:created',     label: uiText.webhooks.smsCreatedEvent,       group: 'sms' },
  { id: 'sms:status',      label: uiText.webhooks.smsStatusEvent,          group: 'sms' },
  { id: 'sms:deleted',     label: uiText.webhooks.smsDeletedEvent,                 group: 'sms' },
  { id: 'sms:received',    label: uiText.webhooks.smsReceivedEvent,                group: 'sms' },
  { id: 'device:register', label: uiText.webhooks.deviceRegisteredEvent, group: 'device' },
  { id: 'device:info_updated', label: uiText.webhooks.deviceInfoUpdatedEvent, group: 'device' },
  { id: 'device:deleted', label: uiText.webhooks.deviceDeletedEvent, group: 'device' },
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
      error.value = uiText.webhooks.loadFailed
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
