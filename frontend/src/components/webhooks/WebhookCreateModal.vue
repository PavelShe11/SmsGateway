<template>
  <!-- Шаг 1: URL -->
  <JbModal v-if="step === 1" :open="open" title="Подтверждение домена" :width="480" @close="$emit('close')">
    <div style="padding:18px;display:flex;flex-direction:column;gap:14px">
      <div style="font-size:13px;color:var(--fg-muted);line-height:1.55">Введите HTTPS URL вашего вебхука. Мы проверим, что вы контролируете этот домен.</div>
      <div style="display:flex;flex-direction:column;gap:6px">
        <div style="font-size:11px;font-weight:700;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em">url вебхука</div>
        <BaseInput v-model="url" icon="externalLink" mono full placeholder="https://example.com/hook" @enter="submitUrl"/>
        <div v-if="urlErr" style="font-size:12px;color:var(--sem-error);display:inline-flex;align-items:center;gap:5px">
          <AppIcon name="alertTriangle" :size="12" color="currentColor"/>{{ urlErr }}
        </div>
      </div>
    </div>
    <div style="padding:12px 16px;border-top:1px solid var(--border-sub);display:flex;gap:8px;justify-content:flex-end">
      <BaseButton variant="secondary" hotkey="esc" @click="$emit('close')">Отмена</BaseButton>
      <BaseButton variant="primary" icon="check" hotkey="ctx.primary" @click="submitUrl">Подтвердить домен</BaseButton>
    </div>
  </JbModal>

  <!-- Шаг 2: токен + секрет + проверка + события -->
  <JbModal v-else :open="open" title="Создание вебхука" :width="600" @close="$emit('close')">
    <template #header-start>
      <BaseButton variant="ghost" icon="arrowLeft" hotkey="ctx.back" aria-label="Назад" title="Назад" @click="back"/>
    </template>
    <div style="padding:18px;display:flex;flex-direction:column;gap:16px;max-height:70vh;overflow:auto">
      <div style="padding:12px;background:rgba(59,130,246,0.06);border:1px solid rgba(59,130,246,0.2);border-radius:8px;display:flex;gap:10px">
        <AppIcon name="info" :size="14" color="#3B82F6" style="margin-top:2px;flex-shrink:0"/>
        <div style="font-size:12px;color:var(--fg);line-height:1.6;min-width:0">
          Настройте сервер так, чтобы <span style="font-family:'JetBrains Mono',monospace;color:#3B82F6;word-break:break-all">GET {{ url.trim() }}</span> возвращал токен ниже в теле ответа (HTTP 200). Первая проверка запустится сразу.
        </div>
      </div>

      <WebhookSecretField label="токен верификации" :value="token" toast="Токен скопирован" hint="Разместите на сервере — он публичен."/>
      <WebhookSecretField label="секрет подписи" :value="secret" toast="Секрет скопирован" hint="Храните в конфиге, не публикуйте. Им проверяется подпись каждого запроса."/>

      <div :style="statusBoxStyle">
        <div style="display:flex;align-items:flex-start;gap:10px">
          <AppIcon :name="statusMeta.icon" :size="14" :color="statusMeta.color" style="flex-shrink:0;margin-top:2px"/>
          <div style="min-width:0;font-size:12px;line-height:1.5;white-space:pre-line;overflow-wrap:anywhere" :style="{ color: check === 'idle' ? 'var(--fg-muted)' : statusMeta.color }">{{ statusMeta.text }}</div>
        </div>
        <BaseButton v-if="!verified" variant="secondary" size="sm" icon="refresh" hotkey="ctx.retry" style="width:100%;justify-content:center" :disabled="check === 'checking' || cooldown > 0" @click="runCheck">
          {{ cooldown > 0 ? `Проверить снова · ${cooldown} с` : 'Проверить снова' }}
        </BaseButton>
      </div>

      <div style="display:flex;flex-direction:column;gap:8px">
        <div style="display:flex;align-items:baseline;justify-content:space-between;gap:8px">
          <div style="font-size:11px;font-weight:700;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em">выберите события</div>
          <HkButton v-if="verified" hk="ctx.all" @click="toggleAll" style="border:none;background:transparent;color:var(--fg-muted);font-family:inherit;font-size:12px;cursor:pointer;padding:0">
            {{ events.size === WEBHOOK_EVENTS.length ? 'Снять все' : 'Выбрать все' }}
          </HkButton>
          <span v-else style="font-size:12px;color:var(--fg-muted)">события доступны после подтверждения домена</span>
        </div>
        <div :style="{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill,minmax(220px,1fr))', gap: '6px', opacity: verified ? 1 : 0.4, pointerEvents: verified ? 'auto' : 'none' }">
          <div v-for="e in WEBHOOK_EVENTS" :key="e.id" @click="toggleEvent(e.id)"
            :style="{ display: 'flex', alignItems: 'center', gap: '10px', padding: '8px 10px', borderRadius: '8px', border: `1px solid ${events.has(e.id) ? 'var(--border-str)' : 'var(--row-hover)'}`, background: events.has(e.id) ? 'var(--bg-card)' : 'transparent', cursor: 'pointer' }">
            <BaseCheckbox :checked="events.has(e.id)" @click="toggleEvent(e.id)"/>
            <span style="font-size:13px;color:var(--fg);flex:1">{{ e.label }}</span>
          </div>
        </div>
      </div>
    </div>
    <div style="padding:12px 16px;border-top:1px solid var(--border-sub);display:flex;gap:8px;align-items:center">
      <span style="flex:1"/>
      <BaseButton variant="secondary" hotkey="esc" @click="$emit('close')">Отмена</BaseButton>
      <BaseButton variant="primary" icon="webhook" hotkey="ctx.primary" :disabled="!verified || events.size === 0" @click="submit">Создать вебхук</BaseButton>
    </div>
  </JbModal>
</template>

<script setup>
import { ref, computed, watch } from 'vue'
import JbModal from '../ui/JbModal.vue'
import BaseButton from '../ui/BaseButton.vue'
import BaseInput from '../ui/BaseInput.vue'
import BaseCheckbox from '../ui/BaseCheckbox.vue'
import AppIcon from '../ui/AppIcon.vue'
import HkButton from '../hotkeys/HkButton.vue'
import WebhookSecretField from './WebhookSecretField.vue'
import { WEBHOOK_EVENTS } from '../../stores/webhooks'
import { getWebhookCredentials, verifyWebhook, createWebhook } from '../../api/webhooks'

const props = defineProps({ open: Boolean, existingUrls: { type: Array, default: () => [] } })
const emit = defineEmits(['close', 'created'])

const VERIFY_COOLDOWN = 5

const step = ref(1)
const url = ref('https://')
const urlErr = ref('')
const token = ref('')
const secret = ref('')
const check = ref('idle')      // idle | checking | failed | ok
const cooldown = ref(0)
const events = ref(new Set(WEBHOOK_EVENTS.map(e => e.id)))
const verified = computed(() => check.value === 'ok')

// Модалка не размонтируется между открытиями (JbModal лишь прячет DOM),
// поэтому состояние сбрасываем сами при каждом новом открытии.
watch(() => props.open, (isOpen) => {
  if (!isOpen) return
  step.value = 1
  url.value = 'https://'
  urlErr.value = ''
  token.value = ''
  secret.value = ''
  check.value = 'idle'
  cooldown.value = 0
  events.value = new Set(WEBHOOK_EVENTS.map(e => e.id))
})

async function submitUrl() {
  const value = url.value.trim()
  if (!/^https:\/\/[^\s/.]+\.[^\s]+$/.test(value)) {
    urlErr.value = 'Введите корректный HTTPS URL'
    return
  }
  // Дубликат ловится и здесь, и на сервере: локальная проверка избавляет от
  // лишнего шага модалки, серверный UNIQUE закрывает гонку двух вкладок.
  if (props.existingUrls.includes(value)) {
    urlErr.value = 'Вебхук с этим URL уже существует'
    return
  }
  urlErr.value = ''
  const creds = await getWebhookCredentials(value)
  token.value = creds.token
  secret.value = creds.secret
  step.value = 2
  runCheck()
}

async function runCheck() {
  check.value = 'checking'
  try {
    const { verified: ok } = await verifyWebhook(url.value.trim())
    check.value = ok ? 'ok' : 'failed'
  } catch {
    check.value = 'failed'
  }
  // Cooldown ставится после любого исхода: он защищает не нас, а чужой сервер,
  // по которому иначе можно молотить нашими руками.
  if (check.value !== 'ok') startCooldown()
}

function startCooldown() {
  cooldown.value = VERIFY_COOLDOWN
  const tick = setInterval(() => {
    if (--cooldown.value <= 0) clearInterval(tick)
  }, 1000)
}

function toggleEvent(id) {
  const next = new Set(events.value)
  next.has(id) ? next.delete(id) : next.add(id)
  events.value = next
}

function toggleAll() {
  events.value = events.value.size === WEBHOOK_EVENTS.length ? new Set() : new Set(WEBHOOK_EVENTS.map(e => e.id))
}

function back() {
  step.value = 1
  check.value = 'idle'
}

async function submit() {
  try {
    const hook = await createWebhook(url.value.trim(), [...events.value])
    emit('created', hook)
  } catch (e) {
    // 409 возможен и после успешной проверки — вебхук могли создать в другой
    // вкладке, пока эта модалка была открыта.
    if (e.response?.status === 409) {
      step.value = 1
      urlErr.value = 'Вебхук с этим URL уже существует'
      return
    }
    if (e.response?.status === 412) {
      check.value = 'failed'
      return
    }
    throw e
  }
}

const statusMeta = computed(() => {
  const u = url.value.trim()
  return {
    checking: { color: '#3B82F6', icon: 'loader', text: `Проверяем GET ${u}…` },
    // Текст фиксированный — серверную причину отказа не показываем.
    failed:   { color: 'var(--sem-warning)', icon: 'alertTriangle', text: `Домен не подтверждён. Проверьте: GET ${u} доступен снаружи, отвечает 200,\nа в теле ответа — токен и ничего лишнего.` },
    ok:       { color: 'var(--sem-success)', icon: 'check', text: 'Домен подтверждён. Выберите события.' },
    idle:     { color: 'var(--fg-muted)', icon: 'info', text: 'Разместите токен на сервере и нажмите «Проверить снова»' },
  }[check.value]
})

const statusBoxStyle = computed(() => ({
  padding: '10px 12px',
  background: 'var(--bg-gutter)',
  border: `1px solid ${check.value === 'ok' ? 'rgba(62,207,106,0.35)' : check.value === 'failed' ? 'rgba(245,158,11,0.3)' : 'var(--row-hover)'}`,
  borderRadius: '8px',
  display: 'flex',
  flexDirection: 'column',
  gap: '10px',
}))
</script>
