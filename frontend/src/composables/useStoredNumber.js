import { ref, watch } from 'vue'

export function useStoredNumber(key, fallback, min, max) {
  const clamp = value => Math.min(max, Math.max(min, value))
  let initial = fallback
  try {
    const saved = localStorage.getItem(key)
    if (saved !== null && saved.trim() !== '' && Number.isFinite(Number(saved))) initial = clamp(Number(saved))
  } catch { /* Настройки необязательны, если браузер запретил хранилище. */ }
  const value = ref(initial)
  watch(value, next => {
    try { localStorage.setItem(key, String(clamp(next))) }
    catch { /* Изменение размера работает и без хранилища. */ }
  })
  return value
}
