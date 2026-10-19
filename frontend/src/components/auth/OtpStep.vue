<template>
  <div style="display:flex;flex-direction:column;gap:12px">
    <div @paste.prevent="onPaste" style="display:flex;gap:6px">
        <input
          v-for="(_, i) in 6"
          :key="i"
          :ref="el => { if (el) inputs[i] = el }"
          v-model="digits[i]"
          type="text"
          inputmode="numeric"
          maxlength="1"
          :disabled="loading"
          :style="getInputStyle(i)"
          @input="onInput(i, $event)"
          @keydown.backspace="onBackspace(i)"
        />
      </div>

      <p v-if="error" style="color:var(--sem-error);font-size:11px;font-family:'JetBrains Mono',monospace;display:flex;align-items:center;gap:5px;margin:0">
        <AppIcon name="alertTriangle" :size="11" color="currentColor"/> {{ error }}
      </p>

    <div style="display:flex;align-items:center;justify-content:space-between;font-size:12px;color:var(--fg-muted);font-family:'JetBrains Mono',monospace">
      <span>{{ resendCooldown > 0 ? formatCd(resendCooldown) : 'Код истёк' }}</span>
      <HkButton hk="ctx.retry" :disabled="resendCooldown > 90 || loading" @click="emit('resend')" :style="{
        background:'transparent',border:'none',cursor: resendCooldown > 90 ? 'not-allowed' : 'pointer',
        color: resendCooldown > 90 ? 'var(--fg-disabled)' : 'var(--accent)',
        fontFamily:'\'Manrope\',system-ui,sans-serif',fontSize:'12px',fontWeight:600,padding:0
      }">Выслать снова</HkButton>
    </div>

    <BaseButton variant="primary" size="lg" full hotkey="ctx.primary" :disabled="!isFull || loading" @click="submit">
      {{ loading ? 'Проверка...' : 'Войти' }}
    </BaseButton>

    <HkButton hk="ctx.back" @click="emit('back')" style="background:transparent;border:none;cursor:pointer;color:var(--fg-muted);font-size:12px;font-family:inherit;padding:4px 0;text-align:center">
      ← Другой email
    </HkButton>
  </div>
</template>

<script setup>
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import BaseButton from '../ui/BaseButton.vue'
import AppIcon from '../ui/AppIcon.vue'
import HkButton from '../hotkeys/HkButton.vue'

const props = defineProps({
  email: String,
  loading: Boolean,
  error: String,
  expiresAt: Number,
})

const emit = defineEmits(['submit', 'back', 'resend'])

const digits = ref(Array(6).fill(''))
const inputs = ref([])

function secondsUntil(unixTs) {
  if (!unixTs) return 120
  return Math.max(0, Math.round(unixTs - Date.now() / 1000))
}

const resendCooldown = ref(secondsUntil(props.expiresAt))

watch(() => props.expiresAt, (val) => {
  resendCooldown.value = secondsUntil(val)
})

let timer = null

onMounted(() => {
  inputs.value[0]?.focus()
  timer = setInterval(() => {
    if (resendCooldown.value > 0) resendCooldown.value--
  }, 1000)
})

onUnmounted(() => clearInterval(timer))

const isFull = computed(() => digits.value.every(d => d.length === 1))

function getInputStyle(i) {
  return {
    flex: 1,
    minWidth: 0,
    height: '52px',
    textAlign: 'center',
    background: 'var(--bg-editor)',
    border: `1px solid ${props.error ? 'var(--sem-error)' : (digits.value[i] ? 'var(--border-str)' : 'var(--border-sub)')}`,
    borderRadius: '4px',
    color: 'var(--fg)',
    fontFamily: "'JetBrains Mono', monospace",
    fontSize: '22px',
    fontWeight: 700,
    outline: 'none',
  }
}

function onInput(index, event) {
  const val = event.target.value.replace(/\D/g, '')
  digits.value[index] = val.slice(-1)
  if (val && index < 5) inputs.value[index + 1]?.focus()
}

function onBackspace(index) {
  if (!digits.value[index] && index > 0) {
    digits.value[index - 1] = ''
    inputs.value[index - 1]?.focus()
  }
}

function onPaste(event) {
  const text = (event.clipboardData?.getData('text') || '').replace(/\D/g, '').slice(0, 6)
  text.split('').forEach((char, i) => { digits.value[i] = char })
  inputs.value[Math.min(text.length, 5)]?.focus()
}

function submit() {
  if (!isFull.value) return
  emit('submit', digits.value.join(''))
}

function formatCd(s) {
  return `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`
}
</script>
