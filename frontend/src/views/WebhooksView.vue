<template>
  <div class="az-page" style="flex:1;display:flex;flex-direction:column;background:var(--bg-page);color:var(--fg);min-height:0;overflow-y:auto">

    <div class="az-page-head webhooks-head">
      <div style="font-size:13px;color:var(--fg-muted)">{{ uiText.webhooks.intro }}</div>
      <div class="webhooks-actions" style="display:flex;align-items:center;gap:10px;flex-shrink:0">
        <span v-if="atLimit" class="webhooks-limit" style="font-size:12px;color:var(--fg-muted);display:inline-flex;align-items:center;gap:5px">
          <AppIcon name="info" :size="12" color="currentColor"/>{{ uiText.webhooks.limitReached(WEBHOOK_LIMIT) }}
        </span>
        <BaseButton variant="secondary" icon="refresh" hotkey="webhooks.refresh" @click="refresh">{{ uiText.common.refresh }}</BaseButton>
        <BaseButton variant="primary" icon="plus" hotkey="webhooks.create" :disabled="atLimit" @click="creating = true">{{ uiText.webhooks.addWebhook }}</BaseButton>
      </div>
    </div>

    <div style="flex-shrink:0;display:flex;flex-direction:column;gap:12px">
      <WebhookHowItWorks/>

      <div style="background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;overflow:hidden;flex-shrink:0">
        <div style="padding:12px 16px;display:flex;align-items:center;gap:8px;border-bottom:1px solid var(--border-sub)">
          <AppIcon name="webhook" :size="14" color="var(--fg-muted)"/>
          <span style="font-size:14px;font-weight:800;color:var(--fg);letter-spacing:-0.01em">{{ uiText.webhooks.yourWebhooks }}</span>
          <span v-if="store.hooks.length" :style="{ marginLeft: 'auto', fontFamily: '\'JetBrains Mono\',monospace', fontSize: '12px', color: atLimit ? 'var(--sem-warning)' : 'var(--fg-muted)' }">{{ store.hooks.length }} / {{ WEBHOOK_LIMIT }}</span>
        </div>
        <div style="overflow-x:auto;overflow-y:hidden">
            <EmptyState v-if="!store.hooks.length"
              :text="uiText.webhooks.empty"
              :hint="uiText.webhooks.createFirstHint"/>
            <table v-else style="width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
              <thead>
                <tr style="background:var(--bg-gutter);position:sticky;top:0;z-index:1">
                  <th :style="{ ...thStyle, minWidth: '240px', width: '35%' }">{{ uiText.common.url }}</th>
                  <th :style="thStyle">{{ uiText.webhooks.eventsHeader }}</th>
                  <th :style="thStyle">{{ uiText.common.statusHeader }}</th>
                  <th class="hide-mobile" :style="thStyle">{{ uiText.webhooks.lastDeliveryHeader }}</th>
                  <th :style="{ ...thStyle, width: '110px' }"/>
                </tr>
              </thead>
              <TransitionGroup tag="tbody" v-bind="rowMotion">
                <tr v-if="store.loading && !store.hooks.length" key="loading">
                  <td colspan="5" style="padding:24px;text-align:center;color:var(--fg-muted);font-family:'JetBrains Mono',monospace">{{ uiText.common.loadingComment }}</td>
                </tr>
                <tr v-for="w in store.hooks" :key="w.id" v-flash="JSON.stringify([w.url, w.events, w.is_active])"
                  @mouseenter="hovered = w.id" @mouseleave="hovered = null"
                  @click="editing = { ...w, events: [...w.events] }"
                  :style="{ background: hovered === w.id ? 'var(--row-hover)' : 'transparent', cursor: 'pointer' }">
                  <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', wordBreak: 'break-all' }">{{ w.url }}</td>
                  <td :style="tdStyle">
                    <div style="display:flex;flex-wrap:wrap;gap:4px">
                      <span v-for="e in w.events" :key="e" :style="chipStyle(e)">{{ eventLabel(e) }}</span>
                    </div>
                  </td>
                  <td :style="tdStyle">
                    <span :style="{ display:'inline-flex', alignItems:'center', gap:'4px', fontSize:'11px', color: w.is_active ? 'var(--sem-success)' : 'var(--fg-disabled)', fontWeight:600 }">
                      <span :style="{ width:'6px', height:'6px', borderRadius:'50%', background: w.is_active ? 'var(--sem-success)' : 'var(--fg-disabled)' }"/>
                      {{ w.is_active ? uiText.common.active : uiText.webhooks.paused }}
                    </span>
                  </td>
                  <td class="hide-mobile" :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: 'var(--fg-muted)' }">{{ w.last_status_code ?? uiText.common.unavailable }} · {{ ago(w.last_attempt_at) }}</td>
                  <td :style="tdStyle">
                    <div style="display:flex;gap:4px" @click.stop>
                      <BaseButton variant="ghost" size="sm" :icon="w.is_active ? 'pause' : 'play'" @click="toggleHook(w)">
                        {{ w.is_active ? uiText.webhooks.pause : uiText.common.enable }}
                      </BaseButton>
                      <BaseButton variant="ghost" size="sm" icon="trash" @click="pendingDelete = w"/>
                    </div>
                  </td>
                </tr>
              </TransitionGroup>
            </table>
    
        </div>
      </div>
    </div>

    <JbConfirm
      :open="!!pendingDelete"
      :title="uiText.webhooks.deleteTitle"
      :body="uiText.webhooks.deleteBody(pendingDelete?.url)"
      :confirm-label="uiText.common.delete"
      destructive
      @cancel="pendingDelete = null"
      @confirm="doDelete"
    />

    <WebhookEditModal :open="!!editing" :hook="editing" @close="editing = null"/>

    <WebhookCreateModal
      :open="creating"
      :existing-urls="store.hooks.map(h => h.url)"
      @close="creating = false"
      @created="onCreated"
    />
  </div>
</template>

<script setup>
import { uiText } from '../resources/uiText.js'
import { ref, computed } from 'vue'
import { useWebhooksStore, WEBHOOK_LIMIT, WEBHOOK_EVENTS } from '../stores/webhooks'
import { useScreenData } from '../composables/useScreenData'
import BaseButton from '../components/ui/BaseButton.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import EmptyState from '../components/ui/EmptyState.vue'
import JbConfirm from '../components/ui/JbConfirm.vue'
import WebhookHowItWorks from '../components/webhooks/WebhookHowItWorks.vue'
import WebhookCreateModal from '../components/webhooks/WebhookCreateModal.vue'
import WebhookEditModal from '../components/webhooks/WebhookEditModal.vue'
import { webhookEventColor } from '../components/webhooks/eventColor'
import { emitToast } from '../composables/useToast'
import { useRowMotion, vFlash } from '../composables/rowMotion'
import { thStyle, tdStyle } from '../components/ui/tableStyles'

const store = useWebhooksStore()

const creating = ref(false)
const editing = ref(null)
const hovered = ref(null)
const pendingDelete = ref(null)
const rowMotion = useRowMotion(() => store.hooks.map(w => w.id))

const atLimit = computed(() => store.hooks.length >= WEBHOOK_LIMIT)
const eventLabel = id => WEBHOOK_EVENTS.find(e => e.id === id)?.label || id

const chipStyle = id => ({
  display: 'inline-flex',
  alignItems: 'center',
  padding: '2px 8px',
  borderRadius: '999px',
  background: webhookEventColor(WEBHOOK_EVENTS.find(e => e.id === id)?.group) + '14',
  color: webhookEventColor(WEBHOOK_EVENTS.find(e => e.id === id)?.group),
  fontSize: '11px',
  whiteSpace: 'nowrap',
})

// Относительное время считается один раз при отрисовке: колонка не живая,
// стрима на вебхуки нет, данные обновляются заходом на страницу.
function ago(ts) {
  if (!ts) return uiText.common.unavailable
  const mins = Math.floor((Date.now() / 1000 - ts) / 60)
  if (mins < 1) return uiText.common.justNow
  if (mins < 60) return uiText.common.minutesAgo(mins)
  const hours = Math.floor(mins / 60)
  if (hours < 24) return uiText.common.hoursAgo(hours)
  return uiText.common.daysAgo(Math.floor(hours / 24))
}

async function toggleHook(w) {
  try {
    await store.toggle(w.id, !w.is_active)
    emitToast({ text: !w.is_active ? uiText.webhooks.enabled : uiText.webhooks.pausedToast })
  } catch {
    emitToast({ text: uiText.webhooks.updateFailed, kind: 'error' })
  }
}

async function doDelete() {
  if (!pendingDelete.value) return
  const url = pendingDelete.value.url
  try {
    await store.remove(pendingDelete.value.id)
    emitToast({ text: uiText.webhooks.deleted(url) })
  } catch {
    emitToast({ text: uiText.webhooks.deleteFailed, kind: 'error' })
  }
  pendingDelete.value = null
}

function onCreated(hook) {
  store.hooks.unshift(hook)
  creating.value = false
  emitToast({ text: uiText.webhooks.created })
}

async function refresh() {
  await store.fetchHooks()
  emitToast(store.error ? { text: uiText.common.refreshListFailed, kind: 'error' } : { text: uiText.common.listUpdated })
}

useScreenData({
  key: 'webhooks',
  kinds: ['webhook'],
  hasData: () => store.hooks.length > 0,
  load: async () => { await store.fetchHooks(); return !store.error },
})
</script>

<style scoped>
@media (max-width: 820px) {
  .webhooks-head { flex-direction: column; align-items: stretch; }
  .webhooks-actions { flex-wrap: wrap; }
  .webhooks-limit { flex-basis: 100%; }
  .webhooks-limit svg { flex-shrink: 0; }
}
</style>
