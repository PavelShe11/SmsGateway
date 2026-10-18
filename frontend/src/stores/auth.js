import { defineStore } from 'pinia'
import { ref } from 'vue'
import { sendCode, verifyCode, logout as apiLogout } from '../api/auth'
import { checkSession as apiCheckSession } from '../api/user'
import { closeEventStream } from '../composables/useServerEvents'

// Пауза между проверками сессии, пока сервер недоступен.
const SESSION_RETRY_MS = 3000

export const useAuthStore = defineStore('auth', () => {
  const isAuthenticated = ref(false)
  const sessionReady = ref(false)
  // sessionRetrying — проверка сессии сорвалась не по 401 и повторяется. Пока так,
  // App.vue показывает заглушку: при 500 флага serverUnreachable нет, а роутер ждёт
  // initSession, и без заглушки экран остался бы пустым.
  const sessionRetrying = ref(false)
  const email = ref('')
  const loading = ref(false)
  const error = ref(null)
  const codeExpiresAt = ref(null)

  async function requestCode(userEmail) {
    loading.value = true
    error.value = null
    try {
      const res = await sendCode(userEmail)
      email.value = userEmail
      localStorage.setItem('user_email', userEmail)
      codeExpiresAt.value = res.data?.expires_at ?? null
      return true
    } catch (e) {
      error.value = e.response?.data?.error || 'Failed to send code'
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
      if (localStorage.getItem('user_email')) {
        email.value = localStorage.getItem('user_email')
      }
      return true
    } catch (e) {
      error.value = e.response?.data?.error || 'Invalid or expired code'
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
      localStorage.removeItem('user_email')
      closeEventStream()
    }
  }

  let sessionPromise = null

  async function initSession() {
    if (sessionPromise) return sessionPromise
    sessionPromise = (async () => {
      loading.value = true
      try {
        // На вопрос «есть ли сессия» отвечают только 200 и 401. Всё остальное — сеть, 5xx —
        // значит, что сервер не смог ответить: ждём его, иначе сбой backend отправлял бы на вход.
        for (;;) {
          try {
            await apiCheckSession()
            isAuthenticated.value = true
            email.value = localStorage.getItem('user_email') || ''
            break
          } catch (e) {
            if (e.response?.status === 401) {
              isAuthenticated.value = false
              break
            }
            sessionRetrying.value = true
            await new Promise((resolve) => setTimeout(resolve, SESSION_RETRY_MS))
          }
        }
      } finally {
        loading.value = false
        sessionReady.value = true
      }
    })()
    return sessionPromise
  }

  return { isAuthenticated, sessionReady, sessionRetrying, email, loading, error, codeExpiresAt, requestCode, confirmCode, signOut, initSession }
})
