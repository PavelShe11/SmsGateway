<template>
  <div class="step">
    <p class="subtitle">
      Код отправлен на <strong>{{ email }}</strong>
    </p>

    <form @submit.prevent="submit">
      <div class="otp-inputs">
        <input
          v-for="(_, i) in 6"
          :key="i"
          :ref="el => { if (el) inputs[i] = el }"
          v-model="digits[i]"
          type="text"
          inputmode="numeric"
          maxlength="1"
          class="otp-input"
          :class="{ 'otp-input--error': error }"
          :disabled="loading"
          @input="onInput(i, $event)"
          @keydown.backspace="onBackspace(i)"
          @paste.prevent="onPaste($event)"
        />
      </div>

      <p v-if="error" class="error-text">{{ error }}</p>

      <button type="submit" :disabled="!isFull || loading" class="btn-primary">
        <span v-if="loading">Проверка...</span>
        <span v-else>Войти</span>
      </button>
    </form>

    <div class="footer-links">
      <button type="button" class="link-btn" @click="emit('back')" :disabled="loading">
        Назад
      </button>
      <button
        type="button"
        class="link-btn"
        :disabled="resendCooldown > 0 || loading"
        @click="emit('resend')"
      >
        <span v-if="resendCooldown > 0">Повторить через {{ resendCooldown }}с</span>
        <span v-else>Отправить повторно</span>
      </button>
    </div>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'

const props = defineProps({
  email: String,
  loading: Boolean,
  error: String,
})

const emit = defineEmits(['submit', 'back', 'resend'])

const digits = ref(Array(6).fill(''))
const inputs = ref([])
const resendCooldown = ref(120)

let timer = null

onMounted(() => {
  inputs.value[0]?.focus()
  timer = setInterval(() => {
    if (resendCooldown.value > 0) resendCooldown.value--
  }, 1000)
})

onUnmounted(() => clearInterval(timer))

const isFull = computed(() => digits.value.every(d => d.length === 1))

function onInput(index, event) {
  const val = event.target.value.replace(/\D/g, '')
  digits.value[index] = val.slice(-1)
  if (val && index < 5) {
    inputs.value[index + 1]?.focus()
  }
}

function onBackspace(index) {
  if (!digits.value[index] && index > 0) {
    digits.value[index - 1] = ''
    inputs.value[index - 1]?.focus()
  }
}

function onPaste(event) {
  const text = event.clipboardData.getData('text').replace(/\D/g, '').slice(0, 6)
  text.split('').forEach((char, i) => {
    digits.value[i] = char
  })
  inputs.value[Math.min(text.length, 5)]?.focus()
}

function submit() {
  if (!isFull.value) return
  emit('submit', digits.value.join(''))
}
</script>

<style scoped>
.subtitle {
  font-size: 14px;
  color: var(--text-muted);
  text-align: center;
  margin-bottom: 24px;
}

.otp-inputs {
  display: flex;
  gap: 10px;
  justify-content: center;
  margin-bottom: 16px;
}

.otp-input {
  width: 44px;
  height: 52px;
  text-align: center;
  font-size: 20px;
  font-weight: 600;
  border: 1.5px solid var(--input-border);
  border-radius: 10px;
  background: var(--input-bg);
  color: var(--text-main);
  outline: none;
  transition: border-color 0.2s;
}

.otp-input:focus {
  border-color: var(--input-border-focus);
}

.otp-input--error {
  border-color: var(--error);
}

.otp-input:disabled {
  opacity: 0.6;
}

.error-text {
  color: var(--error);
  font-size: 13px;
  margin-bottom: 12px;
  text-align: center;
}

.btn-primary {
  width: 100%;
  padding: 13px;
  background: var(--primary);
  color: white;
  border: none;
  border-radius: 10px;
  font-size: 15px;
  font-weight: 600;
  transition: background 0.2s;
  margin-bottom: 16px;
}

.btn-primary:hover:not(:disabled) {
  background: var(--primary-hover);
}

.btn-primary:disabled {
  background: var(--primary-disabled);
  cursor: not-allowed;
}

.footer-links {
  display: flex;
  justify-content: space-between;
}

.link-btn {
  background: none;
  border: none;
  color: var(--text-link);
  font-size: 13px;
  padding: 0;
}

.link-btn:hover:not(:disabled) {
  text-decoration: underline;
}

.link-btn:disabled {
  color: var(--text-muted);
  cursor: not-allowed;
}
</style>
