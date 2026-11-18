<template>
  <div style="display:flex;flex-direction:column;gap:12px">
    <div class="otp-code">
      <div aria-hidden="true" style="display:flex;gap:6px">
        <div v-for="(_, i) in 6" :key="i" :style="getInputStyle(i)">
          <span class="otp-digit" :class="{ 'otp-caret': focused && i === activeDigit }">{{ digits[i] }}</span>
        </div>
      </div>
      <input
        ref="input"
        class="otp-input"
        :value="code"
        type="text"
        inputmode="numeric"
        autocomplete="one-time-code"
        :aria-label="uiText.auth.otpLabel"
        :disabled="loading"
        @focus="focused = true"
        @blur="focused = false"
        @select="updateSelection"
        @click="updateSelection"
        @keyup="updateSelection"
        @input="onInput"
        @keydown.enter="submit"
      />
    </div>

      <p v-if="error" style="color:var(--sem-error);font-size:11px;font-family:'JetBrains Mono',monospace;display:flex;align-items:center;gap:5px;margin:0">
        <AppIcon name="alertTriangle" :size="11" color="currentColor"/> {{ error }}
      </p>

    <div style="display:flex;align-items:center;justify-content:space-between;font-size:12px;color:var(--fg-muted);font-family:'JetBrains Mono',monospace">
      <span>{{ resendCooldown > 0 ? formatCd(resendCooldown) : uiText.auth.otpExpired }}</span>
      <HkButton hk="ctx.retry" :disabled="resendCooldown > 0 || loading" @click="emit('resend')" :style="{
        background:'transparent',border:'none',cursor: resendCooldown > 0 ? 'not-allowed' : 'pointer',
        color: resendCooldown > 0 ?'var(--fg-disabled)' : 'var(--accent)',
        fontFamily:'\'Manrope\',system-ui,sans-serif',fontSize:'12px',fontWeight:600,padding:0
      }">{{ uiText.auth.resendCode }}</HkButton>
    </div>

    <BaseButton variant="primary" size="lg" full hotkey="ctx.primary" :disabled="!isFull || loading" @click="submit">
      {{ loading ? uiText.auth.verifying : uiText.auth.signIn }}
    </BaseButton>

    <HkButton hk="ctx.back" @click="emit('back')" style="background:transparent;border:none;cursor:pointer;color:var(--fg-muted);font-size:12px;font-family:inherit;padding:4px 0;text-align:center">
      {{ uiText.auth.changeEmail }}
    </HkButton>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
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

const code = ref('')
const digits = computed(() => Array.from({ length: 6 }, (_, i) => code.value[i] ?? ''))
const input = ref(null)
const focused = ref(false)
const activeDigit = ref(0)

function updateSelection() {
  activeDigit.value = Math.min(input.value?.selectionStart ?? code.value.length, 5)
}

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
  input.value?.focus({ preventScroll: true })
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
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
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

function onInput(event) {
  code.value = event.target.value.replace(/\D/g, '').slice(0, 6)
  event.target.value = code.value
  updateSelection()
}

function submit() {
  if (!isFull.value) return
  emit('submit', digits.value.join(''))
}

function formatCd(s) {
  return `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`
}
</script>

<style scoped>
.otp-code {
  position: relative;
  border-radius: 4px;
}
.otp-digit {
  position: relative;
}
.otp-caret::after {
  content: '';
  position: absolute;
  top: 50%;
  transform: translateY(-50%);
  right: -1px;
  height: 1em;
  width: 1px;
  background: currentColor;
  animation: caret-blink 1s step-end infinite;
}
@keyframes caret-blink {
  50% { opacity: 0; }
}
@media (prefers-reduced-motion: reduce) {
  .otp-caret::after { animation: none; }
}
.otp-input {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
  opacity: 0;
  font-size: 22px;
  cursor: text;
}
</style>
