// frontend/src/stores/devices.js
import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getDevices, editDevice, unbindDevice } from '../api/devices'

export const useDevicesStore = defineStore('devices', () => {
  const devices = ref([])
  const loading = ref(false)
  const error = ref(null)

  async function fetchDevices() {
    loading.value = true
    error.value = null
    try {
      devices.value = await getDevices()
    } catch (e) {
      error.value = e.response?.data?.error || 'Failed to load devices'
    } finally {
      loading.value = false
    }
  }

  async function updateDevice(device_id, patch) {
    await editDevice({ device_id, ...patch })
    // обновить локально, не перезапрашивать список
    const idx = devices.value.findIndex(d => d.device_id === device_id)
    if (idx !== -1) {
      devices.value[idx] = { ...devices.value[idx], ...patch }
    }
  }

  async function removeDevice(device_id) {
    await unbindDevice(device_id)
    devices.value = devices.value.filter(d => d.device_id !== device_id)
  }

  function syncDevice(fresh) {
    const idx = devices.value.findIndex(d => d.device_id === fresh.device_id)
    if (idx !== -1) devices.value[idx] = { ...devices.value[idx], ...fresh }
  }

  function reset() {
    devices.value = []
    loading.value = false
    error.value = null
  }

  return { devices, loading, error, fetchDevices, updateDevice, removeDevice, syncDevice, reset }
})
