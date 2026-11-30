import { defineStore } from 'pinia'
import { ref } from 'vue'
import { isCancel } from 'axios'
import { getOutgoingCounters, getIncomingCounters, getDashboardDevices } from '../api/stats'

const SKELETON_DELAY_MS = 150

// Загрузка одной части дашборда со своими защитами. Запрос, обогнанный более новым (быстрое
// переключение периода, частые события), отменяется, а его ответ отбрасывается — иначе на
// экране останутся устаревшие числа. Скелетон — только для загрузки, которую запросил
// пользователь (смена периода): живое обновление по SSE цифры не подменяет. Быстрый ответ
// скелетона не видит: он включается, если сервер не ответил за SKELETON_DELAY_MS.
function useLoader(request, data, skeleton) {
  let seq = 0
  let abort
  return async ({ withSkeleton = false } = {}) => {
    const mine = ++seq
    abort?.abort()
    abort = new AbortController()
    const timer = withSkeleton ? setTimeout(() => { if (mine === seq) skeleton.value = true }, SKELETON_DELAY_MS) : null
    try {
      const res = await request(abort.signal)
      if (mine === seq) data.value = res
    } catch (e) {
      if (!isCancel(e)) throw e
    } finally {
      clearTimeout(timer)
      if (mine === seq) skeleton.value = false
    }
  }
}

// Данные дашборда. Исходящие, входящие и устройства — независимые части со своими запросами:
// смена периода перечитывает исходящие и входящие (каждое отдельным запросом), событие
// устройства — только устройства.
export const useStatsStore = defineStore('stats', () => {
  const outgoing = ref(null)
  const incoming = ref(null)
  const devices = ref(null)
  // Сводка устройств: её показывают дашборд и статус-бар. Приходит с запросом устройств
  // дашборда, а вне дашборда — отдельным запросом без списка (fetchSummary).
  const summary = ref(null)
  // Сколько телефонов запрашивает дашборд — столько, сколько влезает в его список.
  // 10 — начальный fit.count в useFitRows: пока список не замерен, он ничего не сообщает.
  const devicesLimit = ref(10)
  const period = ref('24h')
  const outgoingSkeleton = ref(false)
  const incomingSkeleton = ref(false)

  const fetchOutgoing = useLoader(signal => getOutgoingCounters(period.value, { signal }), outgoing, outgoingSkeleton)
  const fetchIncoming = useLoader(signal => getIncomingCounters(period.value, { signal }), incoming, incomingSkeleton)

  let devicesSeq = 0
  async function fetchDevices() {
    const seq = ++devicesSeq
    const data = await getDashboardDevices(devicesLimit.value)
    if (seq === devicesSeq) {
      devices.value = data
      summary.value = data.summary
    }
  }

  async function fetchSummary() {
    const data = await getDashboardDevices(0)
    summary.value = data.summary
  }

  async function setPeriod(p) {
    period.value = p
    await Promise.all([fetchOutgoing({ withSkeleton: true }), fetchIncoming({ withSkeleton: true })])
  }

  function reset() {
    outgoing.value = null
    incoming.value = null
    outgoingSkeleton.value = false
    incomingSkeleton.value = false
    devices.value = null
    summary.value = null
    devicesLimit.value = 10
    period.value = '24h'
  }

  return {
    outgoing, incoming, devices, summary, devicesLimit, period, outgoingSkeleton, incomingSkeleton,
    fetchOutgoing, fetchIncoming, fetchDevices, fetchSummary, setPeriod, reset,
  }
})
