// frontend/src/stores/devices.js
import { defineStore } from 'pinia'
import { ref, reactive } from 'vue'
import { isCancel } from 'axios'
import { getDevices, getDevicesPage, editDevice, unbindDevice } from '../api/devices'

export const useDevicesStore = defineStore('devices', () => {
  // Полный список — экранам, которым нужны все устройства сразу (SMS: выбор и фильтр; балансировка).
  const devices = ref([])
  const loading = ref(false)
  const error = ref(null)
  // Страница таблицы «Устройства» с сервера: { list, pagination, counts }; null — ещё не загружена.
  // query — её вкладка, поиск и номер страницы: живут здесь, чтобы при возврате на экран
  // контролы совпадали со строками.
  const page = ref(null)
  const pageLoading = ref(false)
  const query = reactive({ status: 'all', search: '', page: 1 })
  // Карточки устройств по id: страница устройства показывает их сразу при возврате.
  const details = ref({})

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

  // Ответ, обогнанный более новым запросом (быстрая смена вкладки, страницы, ресайз), отбрасывается.
  let pageSeq = 0
  let pageAbort
  async function fetchPage(params) {
    const seq = ++pageSeq
    pageAbort?.abort()
    pageAbort = new AbortController()
    pageLoading.value = true
    error.value = null
    try {
      const data = await getDevicesPage(params, pageAbort.signal)
      if (seq === pageSeq) page.value = data
    } catch (e) {
      if (seq === pageSeq && !isCancel(e)) error.value = e.response?.data?.error || 'Failed to load devices'
    } finally {
      if (seq === pageSeq) pageLoading.value = false
    }
  }

  // Правка на месте везде, где устройство уже показано: отклик сразу, без перезапроса.
  function patchLocal(device_id, patch) {
    for (const list of [devices.value, page.value?.list ?? []]) {
      const idx = list.findIndex(d => d.device_id === device_id)
      if (idx !== -1) list[idx] = { ...list[idx], ...patch }
    }
  }

  async function updateDevice(device_id, patch) {
    await editDevice({ device_id, ...patch })
    patchLocal(device_id, patch)
  }

  async function removeDevice(device_id) {
    await unbindDevice(device_id)
    devices.value = devices.value.filter(d => d.device_id !== device_id)
    if (page.value) page.value.list = page.value.list.filter(d => d.device_id !== device_id)
    delete details.value[device_id]
  }

  function reset() {
    devices.value = []
    loading.value = false
    error.value = null
    page.value = null
    pageLoading.value = false
    Object.assign(query, { status: 'all', search: '', page: 1 })
    details.value = {}
  }

  return { devices, loading, error, page, pageLoading, query, details, fetchDevices, fetchPage, updateDevice, removeDevice, reset }
})
