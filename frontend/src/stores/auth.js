import { defineStore } from 'pinia'
import { ref } from 'vue'
import { sendCode, verifyCode, logout as apiLogout } from '../api/auth'
import { closeEventStream } from '../composables/useServerEvents'

export const useAuthStore = defineStore('auth', () => {
  // Отдельного запроса «жива ли сессия» нет: вход помнит user_email в localStorage, а истёкшая
  // сессия проявится 401 на первом же запросе экрана (onUnauthorized, регистрирует main.js).
  // ?. — в тестах под Node 26 глобального localStorage может не быть.
  const savedEmail = globalThis.localStorage?.getItem('user_email') ?? ''
  const isAuthenticated = ref(!!savedEmail)
  const email = ref(savedEmail)
  const loading = ref(false)
  const error = ref(null)
  const codeExpiresAt = ref(null)

  async function requestCode(userEmail) {
    loading.value = true
    error.value = null
    try {
      const res = await sendCode(userEmail)
      email.value = userEmail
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
      // Флаг входа — только после подтверждения кода: до него сессии нет.
      localStorage.setItem('user_email', email.value)
      isAuthenticated.value = true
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
      expire()
    }
  }

  // expire — сессии больше нет (выход или 401 от сервера): забыть вход и закрыть поток событий.
  function expire() {
    isAuthenticated.value = false
    email.value = ''
    localStorage.removeItem('user_email')
    closeEventStream()
  }

  return { isAuthenticated, email, loading, error, codeExpiresAt, requestCode, confirmCode, signOut, expire }
})
