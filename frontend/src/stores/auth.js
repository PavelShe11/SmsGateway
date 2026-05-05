import { defineStore } from 'pinia'
import { ref } from 'vue'
import { sendCode, verifyCode, logout as apiLogout } from '../api/auth'
import { checkSession as apiCheckSession } from '../api/user'

export const useAuthStore = defineStore('auth', () => {
  const isAuthenticated = ref(false)
  const sessionReady = ref(false)
  const email = ref('')
  const loading = ref(false)
  const error = ref(null)

  async function requestCode(userEmail) {
    loading.value = true
    error.value = null
    try {
      await sendCode(userEmail)
      email.value = userEmail
      return true
    } catch (e) {
      error.value = e.response?.data?.error || 'Ошибка отправки кода'
      return false
    } finally {
      loading.value = false
    }
  }

  async function confirmCode(code) {
    loading.value = true
    error.value = null
    try {
      await verifyCode(email.value, code)
      isAuthenticated.value = true
      return true
    } catch (e) {
      error.value = e.response?.data?.error || 'Неверный или истёкший код'
      return false
    } finally {
      loading.value = false
    }
  }

  async function signOut() {
    try {
      await apiLogout()
    } finally {
      isAuthenticated.value = false
      email.value = ''
    }
  }

  let sessionPromise = null

  async function initSession() {
    if (sessionPromise) return sessionPromise
    sessionPromise = (async () => {
      loading.value = true
      try {
        await apiCheckSession()
        isAuthenticated.value = true
      } catch {
        isAuthenticated.value = false
      } finally {
        loading.value = false
        sessionReady.value = true
      }
    })()
    return sessionPromise
  }

  return { isAuthenticated, sessionReady, email, loading, error, requestCode, confirmCode, signOut, initSession }
})
