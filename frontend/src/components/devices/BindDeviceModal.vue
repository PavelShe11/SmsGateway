<template>
  <JbModal :open="true" :title="uiText.common.connectDevice" :width="460" @close="$emit('close')">
    <div class="cdm-body">

      <!-- QR code -->
      <div :class="['cdm-qr-wrap', { expired }]">
        <template v-if="loading">
          <div class="cdm-qr-placeholder">
            <span class="cdm-generating">{{ uiText.bindDevice.generating }}</span>
          </div>
        </template>
        <template v-else>
          <img v-if="qrDataUrl" :src="qrDataUrl" width="180" height="180" class="cdm-qr-img" :alt="uiText.bindDevice.qrLabel" />
          <div v-else class="cdm-qr-placeholder">
            <span class="cdm-generating">{{ uiText.bindDevice.renderingQr }}</span>
          </div>
          <Transition name="cdm-overlay">
            <div v-if="expired" class="cdm-expired-overlay">
              <span class="cdm-expired-badge">
                <AppIcon name="alertTriangle" :size="12" color="currentColor" /> {{ uiText.bindDevice.linkExpired }}
              </span>
            </div>
          </Transition>
        </template>
      </div>

      <!-- Link row -->
      <div class="cdm-link-row">
        <span class="cdm-link-text">{{ connectUrl }}</span>
        <HkButton
          hk="ctx.copy"
          :class="['cdm-copy-btn', { copied }]"
          :disabled="expired || !connectUrl"
          @click="copyLink"
        >
          <AppIcon :name="copied ? 'checkCheck' : 'copy'" :size="12" color="currentColor" />
          {{ copied ? uiText.common.copied : uiText.common.copy }}
        </HkButton>
      </div>

      <!-- Hint -->
      <p class="cdm-hint">
        {{ uiText.bindDevice.instructions }}
      </p>

      <!-- Status row -->
      <div class="cdm-status-row">
        <span v-if="expired" class="cdm-status cdm-status--expired">
          <AppIcon name="alertTriangle" :size="11" color="currentColor" />
          {{ uiText.bindDevice.regenerateExpiredLink }}
        </span>
        <span v-else class="cdm-status cdm-status--waiting">
          <span class="cdm-dots">
            <span class="cdm-dot" style="animation-delay:0ms" />
            <span class="cdm-dot" style="animation-delay:200ms" />
            <span class="cdm-dot" style="animation-delay:400ms" />
          </span>
          {{ uiText.bindDevice.waitingForDevice }}
        </span>
        <span :class="['cdm-timer', { low: lowTime, expired }]">{{ timeLeft }}</span>
      </div>

    </div>

    <div class="cdm-footer">
      <BaseButton variant="secondary" hotkey="esc" @click="$emit('close')">{{ uiText.common.close }}</BaseButton>
      <BaseButton
        v-if="expired"
        variant="primary"
        icon="rotateCcw"
        hotkey="ctx.retry"
        :disabled="loading"
        @click="generate"
      >{{ uiText.bindDevice.newLink }}</BaseButton>
    </div>
  </JbModal>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import QRCode from 'qrcode'
import { createConnectLink, getConnectLinkStatus, getDevice } from '../../api/devices'
import AppIcon from '../ui/AppIcon.vue'
import BaseButton from '../ui/BaseButton.vue'
import HkButton from '../hotkeys/HkButton.vue'
import JbModal from '../ui/JbModal.vue'
import { emitToast } from '../../composables/useToast'
import { useServerEvents } from '../../composables/useServerEvents'
import { JB } from '../../tokens'

const emit = defineEmits(['close'])

const connectUrl = ref('')
const expiresAt  = ref(0)
const loading    = ref(false)
const tick       = ref(0)
const copied     = ref(false)
const qrDataUrl  = ref('')
const checking   = ref(false)
let timer = null
let unsubscribeBound = null
let unsubscribeResync = null
let sessionId = ''
let finished = false

const { on, onResync } = useServerEvents()

const secondsLeft = computed(() => {
  // eslint-disable-next-line no-unused-expressions
  tick.value
  return Math.max(0, Math.round(expiresAt.value - Date.now() / 1000))
})

const expired = computed(() => !loading.value && !checking.value && !!connectUrl.value && secondsLeft.value === 0)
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
    // hex из JB, а не var(): qrcode рисует на canvas и понимает только hex
    color: {
      dark:  expired.value ? JB.fgDisabled : '#FFFFFF',
      light: JB.bgEditor,
    },
  })
}

watch(connectUrl, renderQR)
watch(expired,    renderQR)

// subscribeToBound — вызывается один раз на каждую сгенерированную ссылку: у новой
// ссылки новый sessionId, а значит и новое имя события. Старая подписка (если
// пользователь успел сгенерировать новую ссылку после истечения) снимается, иначе
// диалог продолжал бы слушать давно нерелевантную сессию.
async function finishBound(deviceId) {
  if (finished) return
  finished = true
  let deviceName = ''
  try {
    deviceName = (await getDevice(deviceId)).name
  } catch {
    // Устройство точно привязано — тост покажем и без имени, деталь не стоит того,
    // чтобы диалог завис открытым.
  }
  emitToast({
    text: deviceName ? uiText.bindDevice.namedDeviceBound(deviceName) : uiText.bindDevice.deviceBound,
    kind: 'ok',
  })
  emit('close')
}

// Событие bound могло потеряться вместе с соединением: состояние сессии лежит в БД.
// 404 и сбой сети — не повод что-то делать, диалог живёт по своему таймеру.
async function checkBound() {
  if (!sessionId || finished) return
  try {
    const st = await getConnectLinkStatus(sessionId)
    if (st.status === 'bound') await finishBound(st.device_id)
  } catch { /* см. выше */ }
}

// Перед показом «истекло» сверяемся со статусом: привязка могла состояться, пока шла авария сети.
watch(() => !!connectUrl.value && secondsLeft.value === 0, async (zero) => {
  if (!zero) return
  checking.value = true
  await checkBound()
  // после привязки остаётся true: диалог закрывается, красная плашка не нужна
  if (!finished) checking.value = false
})

function subscribeToBound(id) {
  unsubscribeBound?.()
  unsubscribeBound = on(`bound:${id}`, (data) => {
    let deviceId = ''
    try { deviceId = JSON.parse(data).deviceId } catch { /* тост без имени */ }
    finishBound(deviceId)
  })
}

async function generate() {
  loading.value = true
  try {
    const res = await createConnectLink()
    connectUrl.value = res.connect_url
    expiresAt.value  = res.expires_at
    qrDataUrl.value = ''
    sessionId = res.session_id
    subscribeToBound(res.session_id)
  } catch {
    emitToast({ text: uiText.bindDevice.generateLinkFailed, kind: 'error' })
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
  unsubscribeResync = onResync(checkBound)
})
onUnmounted(() => {
  clearInterval(timer)
  unsubscribeBound?.()
  unsubscribeResync?.()
})
</script>

<style scoped>
.cdm-body {
  padding: 18px 18px 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
}

/* QR wrap */
.cdm-qr-wrap {
  padding: 14px;
  background: var(--bg-editor);
  border: 1px solid var(--border-str);
  border-radius: 12px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  position: relative;
  opacity: 1;
  transition: opacity 300ms, border-color 300ms;
  animation: cdm-fadein 220ms ease both;
}
.cdm-qr-wrap.expired {
  border-color: rgba(232, 64, 64, 0.4);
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
  color: var(--fg-muted);
}

/* Expired overlay */
.cdm-expired-overlay {
  position: absolute;
  inset: 0;
  border-radius: 12px;
  display: flex;
  align-items: center;
  justify-content: center;
  backdrop-filter: blur(2px);
}
.cdm-expired-badge {
  background: var(--bg-card);
  border: 1px solid rgba(232, 64, 64, 0.35);
  border-radius: 8px;
  padding: 6px 12px;
  font-family: 'JetBrains Mono', monospace;
  font-size: 12px;
  font-weight: 600;
  color: var(--sem-error);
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
  background: var(--bg-editor);
  border: 1px solid var(--border-str);
  border-radius: 8px;
  padding: 6px 6px 6px 12px;
}
.cdm-link-text {
  flex: 1;
  min-width: 0;
  font-family: 'JetBrains Mono', monospace;
  font-size: 11px;
  color: var(--fg-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.cdm-copy-btn {
  flex-shrink: 0;
  border: none;
  border-radius: 6px;
  cursor: pointer;
  background: var(--bg-card);
  color: var(--fg);
  padding: 6px 10px;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-family: inherit;
  font-size: 12px;
  font-weight: 600;
  transition: background 80ms, color 80ms;
  white-space: nowrap;
}
.cdm-copy-btn:hover:not(:disabled) {
  background: var(--row-hover);
}
.cdm-copy-btn.copied {
  background: rgba(62, 207, 106, 0.12);
  color: var(--sem-success);
}
.cdm-copy-btn:disabled {
  cursor: not-allowed;
  opacity: 0.4;
}

/* Hint */
.cdm-hint {
  width: 100%;
  margin: 0;
  font-size: 13px;
  color: var(--fg-muted);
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
.cdm-status--waiting { color: var(--fg-muted); }
.cdm-status--expired {
  color: var(--sem-error);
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
  background: #FF6400;
  animation: cdm-pulse 1.6s ease-in-out infinite;
}

/* Timer */
.cdm-timer {
  color: var(--fg-muted);
  transition: color 400ms;
}
.cdm-timer.low     { color: var(--sem-warning); }
.cdm-timer.expired { color: var(--sem-error); }

/* Footer */
.cdm-footer {
  padding: 12px 16px;
  border-top: 1px solid var(--border-sub);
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
