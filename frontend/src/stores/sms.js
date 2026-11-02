import { defineStore } from 'pinia'
import { ref, reactive } from 'vue'
import { isCancel } from 'axios'
import { getSms, getSmsCounters, sendSms, deleteSms, cancelSms } from '../api/sms'

export const useSmsStore = defineStore('sms', () => {
  const smsList = ref([])
  const loading = ref(false)
  const error = ref(null)
  const pagination = reactive({ total: 0, page: 1, page_size: 20 })
  const recentList = ref([])
  const counters = reactive({
    total: 0, pending: 0, processing: 0, sent: 0, delivered: 0,
    send_error: 0, delivery_error: 0, canceled: 0, received: 0,
  })
  const filters = reactive({
    search: '', status: [], date_from: null, date_to: null,
    direction: null, device: null, sort_desc: true,
  })

  // SmsView шлёт запросы, не дожидаясь предыдущих (page_size меняется на ресайзе) —
  // ответ, обогнанный более новым запросом, отбрасываем, иначе строк окажется больше, чем влезает.
  let fetchSeq = 0

  // Скелетон вместо строк — только для загрузки, которую запросил пользователь (страница, фильтр,
  // первое открытие): живое обновление по SSE таблицу не подменяет. Быстрый ответ скелетона не видит:
  // он включается, если сервер не ответил за SKELETON_DELAY_MS.
  const skeleton = ref(false)
  const SKELETON_DELAY_MS = 150

  // Фильтры, общие для списка и счётчиков (статус — только у списка).
  function sharedParams() {
    return {
      ...(filters.search && { search: filters.search }),
      ...(filters.date_from && { date_from: filters.date_from }),
      ...(filters.date_to && { date_to: filters.date_to }),
      ...(filters.direction && { direction: filters.direction }),
      ...(filters.device && { device: filters.device }),
    }
  }

  // Размер выборки (для пагинации) — сумма счётчиков выбранных статусов: счётчики приходят отдельным
  // запросом, а смена страницы или вкладки статуса их не перечитывает.
  const STATUS_KEYS = ['pending', 'processing', 'sent', 'delivered', 'send_error', 'delivery_error', 'canceled', 'received']
  function syncTotal() {
    const keys = filters.status.length ? filters.status : STATUS_KEYS
    pagination.total = keys.reduce((n, k) => n + (counters[k] || 0), 0)
  }

  // Новый запрос отменяет предыдущий того же вида: ушедший с экрана ответ не нужен, а backend
  // прерывает запрос к БД, когда клиент разорвал соединение — тяжёлые выборки не копятся в очереди.
  let countersSeq = 0
  let countersAbort
  async function fetchCounters() {
    const seq = ++countersSeq
    countersAbort?.abort()
    countersAbort = new AbortController()
    try {
      const data = await getSmsCounters(sharedParams(), countersAbort.signal)
      if (seq !== countersSeq) return
      Object.assign(counters, data)
      syncTotal()
    } catch (e) {
      if (seq === countersSeq && !isCancel(e)) error.value = e.response?.data?.error || 'Failed to load SMS counters'
    }
  }

  // Список и счётчики вместе: когда изменились данные или фильтры, но не страница.
  function reload(opts) {
    return Promise.all([fetchSms(opts), fetchCounters()])
  }

  let fetchAbort
  async function fetchSms({ withSkeleton = false } = {}) {
    const seq = ++fetchSeq
    fetchAbort?.abort()
    fetchAbort = new AbortController()
    syncTotal()
    loading.value = true
    error.value = null
    const timer = withSkeleton ? setTimeout(() => { if (seq === fetchSeq) skeleton.value = true }, SKELETON_DELAY_MS) : null
    try {
      const params = {
        page: pagination.page,
        page_size: pagination.page_size,
        sort_desc: true,
        ...sharedParams(),
        ...(filters.status.length && { status: filters.status }),
      }
      const data = await getSms(params, fetchAbort.signal)
      if (seq !== fetchSeq) return
      smsList.value = data.sms_list
      Object.assign(pagination, data.pagination)
    } catch (e) {
      if (seq === fetchSeq && !isCancel(e)) error.value = e.response?.data?.error || 'Failed to load SMS'
    } finally {
      clearTimeout(timer)
      if (seq === fetchSeq) { loading.value = false; skeleton.value = false }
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
    await reload()
  }

  // Локальная правка даёт мгновенный отклик, а следом список перечитывается: так
  // обновляются счётчики вкладок, нумерация страницы и сайдбар. Массовые операции
  // передают refresh=false и перечитывают список один раз после цикла.
  async function remove(id, refresh = true) {
    await deleteSms(id)
    smsList.value = smsList.value.filter(s => s.id !== id)
    recentList.value = recentList.value.filter(s => s.id !== id)
    pagination.total--
    if (refresh) await reload()
  }

  async function cancel(id, refresh = true) {
    await cancelSms(id)
    for (const list of [smsList.value, recentList.value]) {
      const s = list.find(s => s.id === id)
      if (s) s.status = 'canceled'
    }
    if (refresh) await reload()
  }

  function reset() {
    smsList.value = []
    recentList.value = []
    loading.value = false
    skeleton.value = false
    error.value = null
    Object.assign(pagination, { total: 0, page: 1, page_size: 20 })
    Object.assign(counters, {
      total: 0, pending: 0, processing: 0, sent: 0, delivered: 0,
      send_error: 0, delivery_error: 0, canceled: 0, received: 0,
    })
    Object.assign(filters, {
      search: '', status: [], date_from: null, date_to: null,
      direction: null, device: null, sort_desc: true,
    })
  }

  return { smsList, loading, skeleton, error, pagination, counters, filters, recentList, fetchSms, fetchCounters, reload, fetchRecent, send, remove, cancel, reset }
})
