<template>
  <div style="flex:1;display:flex;flex-direction:column;background:#191919;color:#FFFFFF;min-height:0">

    <!-- Header -->
    <div style="padding:10px 16px;display:flex;align-items:center;justify-content:space-between;border-bottom:1px solid #242424">
      <div>
        <div style="font-size:11px;font-weight:700;color:#666666;text-transform:uppercase;letter-spacing:0.06em">вебхуки</div>
        <div style="font-size:12px;color:#666666;margin-top:2px">Получайте события SMS Gateway на свой HTTP-эндпоинт.</div>
      </div>
      <div style="display:flex;align-items:center;gap:8px">
        <BaseButton variant="secondary" icon="refresh" @click="store.fetchHooks()">Обновить</BaseButton>
        <button v-if="!atLimit" @click="creating = true" style="height:30px;padding:0 12px;border-radius:8px;border:1px solid #FFFFFF;background:#FFFFFF;color:#111111;font-family:inherit;font-size:13px;font-weight:600;cursor:pointer">Создать вебхук</button>
        <span v-else style="font-size:12px;color:#666666">Достигнут лимит</span>
      </div>
    </div>

    <!-- Table -->
    <div style="flex:1;overflow:auto;background:#161616">
      <EmptyState v-if="!store.hooks.length"
        text="// ещё нет вебхуков"
        hint="Нажмите «Создать вебхук», чтобы подключить первый эндпоинт."/>
      <table v-else style="width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
        <thead>
          <tr style="background:#141414;position:sticky;top:0;z-index:1">
            <th :style="thStyle">URL</th>
            <th :style="thStyle">СОБЫТИЯ</th>
            <th :style="thStyle">СТАТУС</th>
            <th class="hide-mobile" :style="thStyle">ПОСЛЕДНЯЯ ДОСТАВКА</th>
            <th :style="{ ...thStyle, width: '110px' }"/>
          </tr>
        </thead>
        <tbody>
          <tr v-if="store.loading && !store.hooks.length">
            <td colspan="5" style="padding:24px;text-align:center;color:#666666;font-family:'JetBrains Mono',monospace">// загрузка...</td>
          </tr>
          <tr v-for="w in store.hooks" :key="w.id"
            @mouseenter="hovered = w.id" @mouseleave="hovered = null"
            :style="{ background: hovered === w.id ? '#242424' : 'transparent' }">
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', wordBreak: 'break-all' }">{{ w.url }}</td>
            <td :style="tdStyle">
              <div style="display:flex;flex-wrap:wrap;gap:4px">
                <span v-for="e in w.events" :key="e" :style="chipStyle">{{ eventLabel(e) }}</span>
              </div>
            </td>
            <td :style="tdStyle">
              <span :style="{ display:'inline-flex', alignItems:'center', gap:'4px', fontSize:'11px', color: w.is_active ? '#3ECF6A' : '#3A3A3A', fontWeight:600 }">
                <span :style="{ width:'6px', height:'6px', borderRadius:'50%', background: w.is_active ? '#3ECF6A' : '#3A3A3A' }"/>
                {{ w.is_active ? 'активен' : 'на паузе' }}
              </span>
            </td>
            <td class="hide-mobile" :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#666666' }">{{ w.last_status_code ?? '—' }} · {{ ago(w.last_attempt_at) }}</td>
            <td :style="tdStyle">
              <div style="display:flex;gap:4px">
                <BaseButton variant="ghost" size="sm" :icon="w.is_active ? 'pause' : 'play'" @click="toggleHook(w)">
                  {{ w.is_active ? 'Пауза' : 'Включить' }}
                </BaseButton>
                <BaseButton variant="ghost" size="sm" icon="trash" @click="pendingDelete = w"/>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <JbConfirm
      :open="!!pendingDelete"
      title="Удалить вебхук?"
      :body="`Вебхук «${pendingDelete?.url}» перестанет получать события немедленно и не подлежит восстановлению.`"
      confirm-label="Удалить"
      destructive
      @cancel="pendingDelete = null"
      @confirm="doDelete"
    />

    <WebhookCreateModal
      :open="creating"
      :existing-urls="store.hooks.map(h => h.url)"
      @close="creating = false"
      @created="onCreated"
    />
  </div>
</template>

<script setup>
import { ref, computed, onMounted } from 'vue'
import { useWebhooksStore, WEBHOOK_LIMIT, WEBHOOK_EVENTS } from '../stores/webhooks'
import BaseButton from '../components/ui/BaseButton.vue'
import EmptyState from '../components/ui/EmptyState.vue'
import JbConfirm from '../components/ui/JbConfirm.vue'
import WebhookCreateModal from '../components/webhooks/WebhookCreateModal.vue'
import { emitToast } from '../composables/useToast'

const store = useWebhooksStore()

const creating = ref(false)
const hovered = ref(null)
const pendingDelete = ref(null)

const atLimit = computed(() => store.hooks.length >= WEBHOOK_LIMIT)
const eventLabel = id => WEBHOOK_EVENTS.find(e => e.id === id)?.label || id

const thStyle = {
  textAlign: 'left',
  padding: '6px 12px',
  height: '26px',
  fontSize: '10px',
  fontWeight: 600,
  color: '#666666',
  textTransform: 'uppercase',
  letterSpacing: '0.06em',
  borderBottom: '1px solid #242424',
  whiteSpace: 'nowrap',
}

const tdStyle = {
  padding: '6px 12px',
  borderBottom: '1px solid #242424',
  color: '#FFFFFF',
  height: '28px',
}

const chipStyle = {
  display: 'inline-flex',
  alignItems: 'center',
  padding: '2px 8px',
  borderRadius: '999px',
  background: '#242424',
  color: '#DCDCDC',
  fontSize: '11px',
  whiteSpace: 'nowrap',
}

// Относительное время считается один раз при отрисовке: колонка не живая,
// стрима на вебхуки нет, данные обновляются заходом на страницу.
function ago(ts) {
  if (!ts) return '—'
  const mins = Math.floor((Date.now() / 1000 - ts) / 60)
  if (mins < 1) return 'только что'
  if (mins < 60) return `${mins} мин назад`
  const hours = Math.floor(mins / 60)
  if (hours < 24) return `${hours} ч назад`
  return `${Math.floor(hours / 24)} дн назад`
}

async function toggleHook(w) {
  try {
    await store.toggle(w.id, !w.is_active)
    emitToast({ text: !w.is_active ? 'Вебхук включён' : 'Вебхук поставлен на паузу' })
  } catch {
    emitToast({ text: 'Не удалось обновить вебхук', kind: 'error' })
  }
}

async function doDelete() {
  if (!pendingDelete.value) return
  const url = pendingDelete.value.url
  try {
    await store.remove(pendingDelete.value.id)
    emitToast({ text: `Вебхук «${url}» удалён` })
  } catch {
    emitToast({ text: 'Не удалось удалить вебхук', kind: 'error' })
  }
  pendingDelete.value = null
}

function onCreated(hook) {
  store.hooks.unshift(hook)
  creating.value = false
  emitToast({ text: 'Вебхук создан' })
}

onMounted(() => store.fetchHooks())
</script>
