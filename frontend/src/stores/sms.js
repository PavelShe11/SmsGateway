import { defineStore } from 'pinia'
import { ref, reactive } from 'vue'
import { getSms, sendSms, deleteSms, cancelSms } from '../api/sms'

export const useSmsStore = defineStore('sms', () => {
  const smsList = ref([])
  const loading = ref(false)
  const error = ref(null)
  const pagination = reactive({ total: 0, page: 1, page_size: 20 })
  const recentList = ref([])
  const counters = reactive({
    total: 0, pending: 0, processing: 0, sent: 0, delivered: 0,
    send_error: 0, delivery_error: 0, canceled: 0,
  })
  const filters = reactive({
    search: '', status: [], date_from: null, date_to: null,
    direction: null, device: null, sort_desc: true,
  })

  // SmsView шлёт запросы, не дожидаясь предыдущих (page_size меняется на ресайзе) —
  // ответ, обогнанный более новым запросом, отбрасываем, иначе строк окажется больше, чем влезает.
  let fetchSeq = 0

  async function fetchSms() {
    const seq = ++fetchSeq
    loading.value = true
    error.value = null
    try {
      const params = {
        page: pagination.page,
        page_size: pagination.page_size,
        sort_desc: true,
        ...(filters.search && { search: filters.search }),
        ...(filters.status.length && { status: filters.status }),
        ...(filters.date_from && { date_from: filters.date_from }),
        ...(filters.date_to && { date_to: filters.date_to }),
        ...(filters.direction && { direction: filters.direction }),
        ...(filters.device && { device: filters.device }),
      }
      const data = await getSms(params)
      if (seq !== fetchSeq) return
      smsList.value = data.sms_list
      Object.assign(pagination, data.pagination)
      Object.assign(counters, data.counters)
    } catch (e) {
      if (seq === fetchSeq) error.value = e.response?.data?.error || 'Failed to load SMS'
    } finally {
      if (seq === fetchSeq) loading.value = false
    }
  }

  // Отдельно от smsList/pagination/filters: тот стор переиспользуется SmsView, который
  // подгоняет page_size под высоту своей таблицы и подмешивает свои фильтры — если бы
  // dashboard брал те же данные, при возврате со страницы SMS он показывал бы обрезанный
  // под чужую таблицу и/или отфильтрованный список.
  async function fetchRecent(limit = 50) {
    const data = await getSms({ page: 1, page_size: limit, sort_desc: true })
    recentList.value = data.sms_list
  }

  async function send(payload) {
    await sendSms(payload)
    pagination.page = 1
    await fetchSms()
  }

  // Локальная правка даёт мгновенный отклик, а следом список перечитывается: так
  // обновляются счётчики вкладок, нумерация страницы и сайдбар. Массовые операции
  // передают refresh=false и перечитывают список один раз после цикла.
  async function remove(id, refresh = true) {
    await deleteSms(id)
    smsList.value = smsList.value.filter(s => s.id !== id)
    recentList.value = recentList.value.filter(s => s.id !== id)
    pagination.total--
    if (refresh) await fetchSms()
  }

  async function cancel(id, refresh = true) {
    await cancelSms(id)
    for (const list of [smsList.value, recentList.value]) {
      const s = list.find(s => s.id === id)
      if (s) s.status = 'canceled'
    }
    if (refresh) await fetchSms()
  }

  function reset() {
    smsList.value = []
    recentList.value = []
    loading.value = false
    error.value = null
    Object.assign(pagination, { total: 0, page: 1, page_size: 20 })
    Object.assign(counters, {
      total: 0, pending: 0, processing: 0, sent: 0, delivered: 0,
      send_error: 0, delivery_error: 0, canceled: 0,
    })
    Object.assign(filters, {
      search: '', status: [], date_from: null, date_to: null,
      direction: null, device: null, sort_desc: true,
    })
  }

  return { smsList, loading, error, pagination, counters, filters, recentList, fetchSms, fetchRecent, send, remove, cancel, reset }
})
