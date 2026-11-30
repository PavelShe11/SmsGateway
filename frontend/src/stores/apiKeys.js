import { uiText } from '../resources/uiText.js'
import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getApiKeys, createApiKey, toggleApiKey, deleteApiKey } from '../api/apiKeys'

export const useApiKeysStore = defineStore('apiKeys', () => {
  const keys = ref([])
  const loading = ref(false)
  const error = ref(null)
  const newKeyValue = ref(null)

  async function fetchKeys() {
    loading.value = true
    error.value = null
    try {
      keys.value = await getApiKeys()
    } catch (e) {
      error.value = uiText.apiKeys.loadFailed
    } finally {
      loading.value = false
    }
  }

  async function create(name) {
    const data = await createApiKey(name)
    newKeyValue.value = data.key
    keys.value.unshift({ id: data.id, name: data.name, is_active: true, created_at: data.created_at, last_used_at: null })
    return data
  }

  async function toggle(id, is_active) {
    await toggleApiKey(id, is_active)
    const k = keys.value.find(k => k.id === id)
    if (k) k.is_active = is_active
  }

  async function remove(id) {
    await deleteApiKey(id)
    keys.value = keys.value.filter(k => k.id !== id)
  }

  function reset() {
    keys.value = []
    loading.value = false
    error.value = null
    newKeyValue.value = null
  }

  return { keys, loading, error, newKeyValue, fetchKeys, create, toggle, remove, reset }
})
