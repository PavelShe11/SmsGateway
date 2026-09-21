import { defineStore } from 'pinia'
import { ref } from 'vue'
import { getStats } from '../api/stats'

export const useStatsStore = defineStore('stats', () => {
  const data = ref(null)
  const loading = ref(false)
  const period = ref('24h')

  async function fetch() {
    loading.value = true
    try {
      data.value = await getStats(period.value)
    } finally {
      loading.value = false
    }
  }

  async function setPeriod(p) {
    period.value = p
    await fetch()
  }

  function reset() {
    data.value = null
    loading.value = false
    period.value = '24h'
  }

  return { data, loading, period, fetch, setPeriod, reset }
})
