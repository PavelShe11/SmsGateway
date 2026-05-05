<!-- frontend/src/components/devices/BindDeviceModal.vue -->
<template>
  <div class="modal-overlay" @click.self="$emit('close')">
    <div class="modal">
      <div class="modal__title">Подключение устройства</div>

      <div v-if="loading" class="modal__loading">Генерация кода...</div>

      <template v-else-if="code">
        <div class="modal__code">{{ code }}</div>
        <div class="modal__hint">Введите этот код в приложение GoSMS для подключения смартфона.</div>
        <div class="modal__timer" :class="{ 'modal__timer--urgent': secondsLeft < 30 }">
          Действителен ещё: {{ timerFormatted }}
        </div>
        <button class="modal__btn" @click="loadCode">Обновить код</button>
      </template>

      <div v-else-if="error" class="modal__error">{{ error }}</div>

      <button class="modal__close" @click="$emit('close')">✕</button>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { generateBindingCode } from '../../api/devices'

defineEmits(['close'])

const code = ref(null)
const expiresAt = ref(null)
const loading = ref(false)
const error = ref(null)
const secondsLeft = ref(0)
let timer = null

const timerFormatted = computed(() => {
  const m = Math.floor(secondsLeft.value / 60)
  const s = secondsLeft.value % 60
  return `${m}:${String(s).padStart(2, '0')}`
})

async function loadCode() {
  loading.value = true
  error.value = null
  code.value = null
  clearInterval(timer)
  try {
    const data = await generateBindingCode()
    code.value = data.code
    expiresAt.value = data.expires_at
    secondsLeft.value = Math.max(0, data.expires_at - Math.floor(Date.now() / 1000))
    timer = setInterval(() => {
      secondsLeft.value = Math.max(0, expiresAt.value - Math.floor(Date.now() / 1000))
      if (secondsLeft.value === 0) clearInterval(timer)
    }, 1000)
  } catch (e) {
    error.value = e.response?.data?.error || 'Ошибка генерации кода'
  } finally {
    loading.value = false
  }
}

onMounted(loadCode)
onUnmounted(() => clearInterval(timer))
</script>

<style scoped>
.modal-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0,0,0,0.55);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 100;
}
.modal {
  position: relative;
  background: #1e1e3a;
  border-radius: 16px;
  padding: 36px 40px;
  min-width: 320px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 16px;
}
.modal__title {
  font-size: 18px;
  font-weight: 600;
  color: #fff;
}
.modal__loading { color: rgba(255,255,255,0.5); font-size: 14px; }
.modal__code {
  font-size: 42px;
  font-weight: 700;
  letter-spacing: 8px;
  color: #7eb8ff;
  font-family: monospace;
}
.modal__hint {
  font-size: 13px;
  color: rgba(255,255,255,0.55);
  text-align: center;
  max-width: 260px;
  line-height: 1.5;
}
.modal__timer {
  font-size: 13px;
  color: rgba(255,255,255,0.45);
}
.modal__timer--urgent { color: #e74c3c; }
.modal__btn {
  background: #3a6fff;
  border: none;
  border-radius: 8px;
  color: #fff;
  padding: 10px 24px;
  font-size: 14px;
  cursor: pointer;
  transition: opacity 0.15s;
}
.modal__btn:hover { opacity: 0.85; }
.modal__error { color: #e74c3c; font-size: 14px; }
.modal__close {
  position: absolute;
  top: 14px;
  right: 14px;
  background: transparent;
  border: none;
  color: rgba(255,255,255,0.4);
  font-size: 18px;
  cursor: pointer;
}
.modal__close:hover { color: #fff; }
</style>
