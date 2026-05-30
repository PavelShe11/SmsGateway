<template>
  <JbModal :open="true" title="// connect device" :width="420" @close="$emit('close')">
    <div class="cdm-body">

      <!-- QR code -->
      <div :class="['cdm-qr-wrap', { expired }]">
        <template v-if="loading">
          <div class="cdm-qr-placeholder">
            <span class="cdm-generating">// generating...</span>
          </div>
        </template>
        <template v-else>
          <img v-if="qrDataUrl" :src="qrDataUrl" width="180" height="180" class="cdm-qr-img" alt="QR code" />
          <div v-else class="cdm-qr-placeholder">
            <span class="cdm-generating">// rendering...</span>
          </div>
          <Transition name="cdm-overlay">
            <div v-if="expired" class="cdm-expired-overlay">
              <span class="cdm-expired-badge">
                <AppIcon name="alertTriangle" :size="12" color="currentColor" /> Link expired
              </span>
            </div>
          </Transition>
        </template>
      </div>

      <!-- Link row -->
      <div class="cdm-link-row">
        <span class="cdm-link-text">{{ connectUrl }}</span>
        <button
          :class="['cdm-copy-btn', { copied }]"
          :disabled="expired || !connectUrl"
          @click="copyLink"
        >
          <AppIcon :name="copied ? 'checkCheck' : 'copy'" :size="12" color="currentColor" />
          {{ copied ? 'Copied' : 'Copy' }}
        </button>
      </div>

      <!-- Hint -->
      <p class="cdm-hint">
        Scan the QR code with the SMS Gateway app, or paste the link directly into the app to connect this device.
      </p>

      <!-- Status row -->
      <div class="cdm-status-row">
        <span v-if="expired" class="cdm-status cdm-status--expired">
          <AppIcon name="alertTriangle" :size="11" color="currentColor" />
          link expired — generate a new one
        </span>
        <span v-else class="cdm-status cdm-status--waiting">
          <span class="cdm-dots">
            <span class="cdm-dot" style="animation-delay:0ms" />
            <span class="cdm-dot" style="animation-delay:200ms" />
            <span class="cdm-dot" style="animation-delay:400ms" />
          </span>
          waiting for device
        </span>
        <span :class="['cdm-timer', { low: lowTime, expired }]">{{ timeLeft }}</span>
      </div>

    </div>

    <div class="cdm-footer">
      <BaseButton variant="secondary" @click="$emit('close')">Close</BaseButton>
      <BaseButton
        v-if="expired"
        variant="primary"
        icon="rotateCcw"
        :disabled="loading"
        @click="generate"
      >New link</BaseButton>
    </div>
  </JbModal>
</template>

<script setup>
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import QRCode from 'qrcode'
import { createConnectLink } from '../../api/devices'
import AppIcon from '../ui/AppIcon.vue'
import BaseButton from '../ui/BaseButton.vue'
import JbModal from '../ui/JbModal.vue'
import { emitToast } from '../../composables/useToast'

defineEmits(['close'])

const connectUrl = ref('')
const expiresAt  = ref(0)
const loading    = ref(false)
const tick       = ref(0)
const copied     = ref(false)
const qrDataUrl  = ref('')
let timer = null

const secondsLeft = computed(() => {
  // eslint-disable-next-line no-unused-expressions
  tick.value
  return Math.max(0, Math.round(expiresAt.value - Date.now() / 1000))
})

const expired = computed(() => !loading.value && !!connectUrl.value && secondsLeft.value === 0)
const lowTime = computed(() => secondsLeft.value <= 60 && !expired.value)

const timeLeft = computed(() => {
  const m = Math.floor(secondsLeft.value / 60)
  const s = secondsLeft.value % 60
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`
})

async function renderQR() {
  if (!connectUrl.value) return
  qrDataUrl.value = await QRCode.toDataURL(connectUrl.value, {
    width: 180,
    margin: 2,
    color: {
      dark: expired.value ? '#5C6370' : '#38BDF8',
      light: '#1B1F24',
    },
  })
}

watch(connectUrl, renderQR)
watch(expired,    renderQR)

async function generate() {
  loading.value = true
  try {
    const res = await createConnectLink()
    connectUrl.value = res.connect_url
    expiresAt.value  = res.expires_at
    qrDataUrl.value = ''
  } catch {
    emitToast({ text: 'Failed to generate link', kind: 'error' })
  } finally {
    loading.value = false
  }
}

function copyLink() {
  const text = connectUrl.value
  if (navigator.clipboard) {
    navigator.clipboard.writeText(text).then(() => {
      copied.value = true
      setTimeout(() => { copied.value = false }, 2000)
    })
  } else {
    const el = document.createElement('textarea')
    el.value = text
    el.style.cssText = 'position:fixed;opacity:0'
    document.body.appendChild(el)
    el.select()
    document.execCommand('copy')
    document.body.removeChild(el)
    copied.value = true
    setTimeout(() => { copied.value = false }, 2000)
  }
}

onMounted(() => {
  generate()
  timer = setInterval(() => { tick.value++ }, 1000)
})
onUnmounted(() => clearInterval(timer))
</script>

<style scoped>
.cdm-body {
  padding: 20px 20px 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
}

/* QR wrap */
.cdm-qr-wrap {
  padding: 12px;
  background: #1B1F24;
  border: 1.5px solid #3C4250;
  border-radius: 8px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  position: relative;
  opacity: 1;
  transition: opacity 300ms, border-color 300ms;
  animation: cdm-fadein 220ms ease both;
}
.cdm-qr-wrap.expired {
  border-color: rgba(255, 107, 104, 0.4);
  opacity: 0.45;
}

.cdm-qr-img {
  display: block;
  border-radius: 4px;
}

.cdm-qr-placeholder {
  width: 180px;
  height: 180px;
  display: flex;
  align-items: center;
  justify-content: center;
}
.cdm-generating {
  font-family: 'JetBrains Mono', monospace;
  font-size: 12px;
  color: #5C6370;
}

/* Expired overlay */
.cdm-expired-overlay {
  position: absolute;
  inset: 0;
  border-radius: 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  backdrop-filter: blur(2px);
}
.cdm-expired-badge {
  background: #1E293B;
  border: 1px solid rgba(255, 107, 104, 0.35);
  border-radius: 6px;
  padding: 6px 12px;
  font-family: 'JetBrains Mono', monospace;
  font-size: 12px;
  font-weight: 600;
  color: #FF6B68;
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

/* Link row */
.cdm-link-row {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 6px;
  background: #1B1F24;
  border: 1px solid #2B313A;
  border-radius: 5px;
  padding: 7px 8px 7px 12px;
}
.cdm-link-text {
  flex: 1;
  min-width: 0;
  font-family: 'JetBrains Mono', monospace;
  font-size: 11px;
  color: #8A9199;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.cdm-copy-btn {
  flex-shrink: 0;
  border: none;
  border-radius: 4px;
  cursor: pointer;
  background: #2B313A;
  color: #8A9199;
  padding: 4px 8px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  font-family: 'Inter', sans-serif;
  font-size: 11px;
  font-weight: 500;
  transition: background 200ms, color 200ms;
  white-space: nowrap;
}
.cdm-copy-btn.copied {
  background: rgba(67, 196, 130, 0.15);
  color: #43C482;
}
.cdm-copy-btn:disabled {
  cursor: not-allowed;
  opacity: 0.4;
}

/* Hint */
.cdm-hint {
  width: 100%;
  margin: 0;
  font-size: 12px;
  color: #8A9199;
  line-height: 1.55;
}

/* Status row */
.cdm-status-row {
  width: 100%;
  margin-bottom: 4px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-family: 'JetBrains Mono', monospace;
  font-size: 11px;
}
.cdm-status {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
.cdm-status--waiting { color: #8A9199; }
.cdm-status--expired {
  color: #FF6B68;
  font-weight: 600;
  gap: 5px;
}

/* Pulsing dots */
.cdm-dots {
  display: inline-flex;
  gap: 3px;
}
.cdm-dot {
  width: 4px;
  height: 4px;
  border-radius: 50%;
  background: #38BDF8;
  animation: cdm-pulse 1.6s ease-in-out infinite;
}

/* Timer */
.cdm-timer {
  color: #8A9199;
  transition: color 400ms;
}
.cdm-timer.low   { color: #CC7832; }
.cdm-timer.expired { color: #FF6B68; }

/* Footer */
.cdm-footer {
  padding: 12px 16px;
  border-top: 1px solid #2B313A;
  display: flex;
  gap: 8px;
  justify-content: flex-end;
}

/* Overlay transition */
.cdm-overlay-enter-active { transition: opacity 200ms; }
.cdm-overlay-leave-active { transition: opacity 150ms; }
.cdm-overlay-enter-from, .cdm-overlay-leave-to { opacity: 0; }

@keyframes cdm-fadein {
  from { opacity: 0; transform: scale(0.97); }
  to   { opacity: 1; transform: scale(1); }
}
@keyframes cdm-pulse {
  0%, 100% { opacity: 0.35; }
  50%       { opacity: 1; }
}
</style>
