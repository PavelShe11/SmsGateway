<template>
  <div class="az-page api-keys-page" style="flex:1;display:flex;flex-direction:column;background:var(--bg-page);color:var(--fg);min-height:0">

    <div class="az-page-head">
      <div style="font-size:13px;color:var(--fg-muted)">Используйте для отправки SMS через HTTP API.</div>
      <div style="display:flex;align-items:center;gap:8px">
        <BaseButton variant="secondary" icon="refresh" hotkey="apikeys.refresh" @click="refresh">Обновить</BaseButton>
        <BaseButton variant="primary" icon="plus" hotkey="apikeys.create" @click="creating = true" :disabled="creating">Создать ключ</BaseButton>
      </div>
    </div>

    <div class="az-table-card">
      <!-- Inline create -->
      <div v-if="creating" class="api-key-create" style="padding:10px 16px;border-bottom:1px solid var(--border-sub);background:rgba(255,100,0,0.04);display:flex;align-items:center;gap:8px">
        <AppIcon class="hide-mobile" name="key" :size="14" color="#FF6400"/>
        <BaseInput class="api-key-name" v-model="newName" aria-label="Название ключа" placeholder="Название ключа" :style="{ flex: 1, maxWidth: '400px' }" @enter="handleCreate"/>
        <div class="api-key-create-actions">
          <BaseButton variant="primary" :disabled="!newName" @click="handleCreate">Создать</BaseButton>
          <BaseButton variant="secondary" @click="cancelCreate">Отмена</BaseButton>
        </div>
      </div>

      <!-- Table -->
      <div ref="tableWrap" class="api-keys-table" style="flex:1;min-height:0;overflow-x:auto;overflow-y:hidden;background:var(--bg-editor)">
        <EmptyState v-if="!store.keys.length"
          text="// ещё нет ключей"
          hint="Нажмите «Создать ключ», чтобы создать первый."/>
        <table v-else :class="['az-fit', { 'az-full': fit.full(pageKeys.length) }]" :style="{ '--row-h': fit.rowH + 'px' }" style="width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
          <thead>
            <tr style="background:var(--bg-gutter);position:sticky;top:0;z-index:1">
              <th :style="{ ...thStyle, width: '32px', paddingRight: 0 }">
                <BaseCheckbox
                  :checked="selected.size === store.keys.length && store.keys.length > 0"
                  :indeterminate="selected.size > 0 && selected.size < store.keys.length"
                  @click="selected.size === store.keys.length ? clearSel() : selectAll()"
                />
              </th>
              <th :style="thStyle">НАЗВАНИЕ</th>
              <th class="hide-mobile" :style="thStyle">КЛЮЧ</th>
              <th :style="thStyle">СТАТУС</th>
              <th class="hide-mobile" :style="thStyle">СОЗДАН</th>
              <th class="hide-mobile" :style="thStyle">ИСПОЛЬЗОВАН</th>
              <th :style="{ ...thStyle, width: '100px' }"/>
            </tr>
          </thead>
          <TransitionGroup tag="tbody" v-bind="rowMotion">
            <tr v-if="store.loading && !store.keys.length" key="loading">
              <td colspan="7" style="padding:24px;text-align:center;color:var(--fg-muted);font-family:'JetBrains Mono',monospace">// загрузка...</td>
            </tr>
            <tr v-for="k in pageKeys" :key="k.id" v-flash="JSON.stringify(k)"
              @mouseenter="hovered = k.id" @mouseleave="hovered = null"
              :style="{ background: selected.has(k.id) ? 'rgba(255,100,0,0.07)' : (hovered === k.id ? 'var(--row-hover)' : 'transparent') }">
              <td :style="{ ...tdStyle, width: '32px', paddingRight: 0 }">
                <BaseCheckbox :checked="selected.has(k.id)" @click="toggleSel(k.id)"/>
              </td>
              <td class="az-flex" :style="tdStyle"><span style="font-weight:500;color:var(--fg)">{{ k.name }}</span></td>
              <td class="hide-mobile" :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: 'var(--fg-muted)' }">{{ k.masked || 'sk_••••••••' }}</td>
              <td :style="tdStyle">
                <span :style="{ display:'inline-flex', alignItems:'center', gap:'4px', fontSize:'11px', color: k.is_active ? 'var(--sem-success)' : 'var(--fg-disabled)', fontWeight:600 }">
                  <span :style="{ width:'6px', height:'6px', borderRadius:'50%', background: k.is_active ? 'var(--sem-success)' : 'var(--fg-disabled)' }"/>
                  {{ k.is_active ? 'активен' : 'отозван' }}
                </span>
              </td>
              <td class="hide-mobile" :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: 'var(--fg-muted)' }">{{ formatDate(k.created_at) }}</td>
              <td class="hide-mobile" :style="{ ...tdStyle, fontSize: '11px', color: 'var(--fg-muted)' }">{{ formatLastUsed(k.last_used_at) }}</td>
              <td :style="tdStyle">
                <div style="display:flex;gap:4px">
                  <BaseButton variant="ghost" size="sm" :icon="k.is_active ? 'ban' : 'check'" @click="toggleKey(k)">
                    {{ k.is_active ? 'Выключить' : 'Включить' }}
                  </BaseButton>
                  <BaseButton variant="ghost" size="sm" icon="trash" @click="pendingDelete = k"/>
                </div>
              </td>
            </tr>
          </TransitionGroup>
        </table>
      </div>

      <!-- пока что-то выделено, на месте пагинации — действия над выделенным -->
      <Pagination v-if="!selected.size" :page="safePage" :total-pages="totalPages" :total="store.keys.length" :page-size="fit.count" @page="page = $event"/>
      <BulkBar
        :count="selected.size"
        :total="store.keys.length"
        :actions="bulkActions"
        @select-all="selectAll"
        @clear="clearSel"
      />
    </div>

    <!-- One-time reveal -->
    <JbModal :open="!!store.newKeyValue" title="Новый API ключ" :width="520" @close="closeReveal">
      <div style="padding:18px">
        <div style="padding:10px;background:rgba(255,184,108,0.08);border:1px solid color-mix(in srgb, var(--sem-warning) 33%, transparent);border-radius:10px;margin-bottom:14px">
          <div style="font-size:12px;color:var(--sem-warning);font-weight:600;display:inline-flex;align-items:center;gap:5px;margin-bottom:4px">
            <AppIcon name="alertTriangle" :size="12" color="currentColor"/> Сохраните ключ сейчас
          </div>
          <div style="font-size:12px;color:var(--fg);line-height:1.5">Ключ показывается только один раз. Сохраните его в безопасном месте — восстановить его потом будет невозможно.</div>
        </div>
        <div style="font-size:11px;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;font-weight:600;margin-bottom:6px">Ключ:</div>
        <div style="padding:12px;background:var(--bg-editor);border:1px solid var(--border-str);border-radius:10px;font-family:'JetBrains Mono',monospace;font-size:13px;color:#FF6400;word-break:break-all;line-height:1.6">{{ store.newKeyValue }}</div>
      </div>
      <div style="padding:10px 14px;border-top:1px solid var(--border-sub);display:flex;gap:8px;justify-content:flex-end">
        <BaseButton variant="secondary" icon="copy" hotkey="ctx.copy" @click="copyKey">Копировать</BaseButton>
        <BaseButton variant="primary" hotkey="ctx.primary" @click="closeReveal">Сохранил</BaseButton>
      </div>
    </JbModal>

    <JbConfirm
      :open="!!pendingDelete"
      title="Удалить API ключ?"
      :body="`Ключ «${pendingDelete?.name}» перестанет работать немедленно и не подлежит восстановлению.`"
      confirm-label="Удалить"
      destructive
      @cancel="pendingDelete = null"
      @confirm="doDelete"
    />
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { useApiKeysStore } from '../stores/apiKeys'
import { useScreenData } from '../composables/useScreenData'
import BaseButton from '../components/ui/BaseButton.vue'
import BaseInput from '../components/ui/BaseInput.vue'
import BaseCheckbox from '../components/ui/BaseCheckbox.vue'
import BulkBar from '../components/ui/BulkBar.vue'
import EmptyState from '../components/ui/EmptyState.vue'
import Pagination from '../components/ui/Pagination.vue'
import { useFitRows } from '../composables/useFitRows'
import { useRowMotion, vFlash } from '../composables/rowMotion'
import { useSelection } from '../composables/useSelection'
import JbModal from '../components/ui/JbModal.vue'
import JbConfirm from '../components/ui/JbConfirm.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import { emitToast } from '../composables/useToast'
import { thStyle, tdStyle } from '../components/ui/tableStyles'

const store = useApiKeysStore()

const creating = ref(false)
const newName = ref('')
const hovered = ref(null)
const pendingDelete = ref(null)
const { selected, toggleSel, selectAll, clearSel } = useSelection(() => store.keys.map(k => k.id))

const tableWrap = ref(null)
const fit = useFitRows(tableWrap)
const page = ref(1)
const totalPages = computed(() => Math.max(1, Math.ceil(store.keys.length / fit.count)))
const safePage = computed(() => Math.min(page.value, totalPages.value))
const pageKeys = computed(() => store.keys.slice((safePage.value - 1) * fit.count, safePage.value * fit.count))
const rowMotion = useRowMotion(() => pageKeys.value.map(k => k.id))
const lastUsedNow = ref(Date.now())
const lastUsedPluralRules = new Intl.PluralRules('ru-RU')
let lastUsedClock

onMounted(() => {
  lastUsedClock = setInterval(() => {
    lastUsedNow.value = Date.now()
  }, 60_000)
})

onUnmounted(() => clearInterval(lastUsedClock))

const bulkActions = computed(() => [
  { label: 'Деактив.', icon: 'pause', onClick: async () => {
    const ids = [...selected.value]
    for (const id of ids) {
      try { await store.toggle(id, false) } catch {}
    }
    emitToast({ text: `Деактивировано ${ids.length}` })
    clearSel()
  }},
  { label: 'Актив.', icon: 'play', onClick: async () => {
    const ids = [...selected.value]
    for (const id of ids) {
      try { await store.toggle(id, true) } catch {}
    }
    emitToast({ text: `Активировано ${ids.length}` })
    clearSel()
  }},
  { label: 'Удалить', icon: 'trash', danger: true, onClick: async () => {
    const ids = [...selected.value]
    for (const id of ids) {
      try { await store.remove(id) } catch {}
    }
    emitToast({ text: `Удалено ${ids.length}` })
    clearSel()
  }},
])

function formatDate(ts) {
  if (!ts) return '—'
  return new Date(typeof ts === 'number' ? ts * 1000 : ts).toLocaleDateString('ru-RU', { year: 'numeric', month: '2-digit', day: '2-digit' })
}

function formatLastUsed(ts) {
  if (ts == null) return 'Не использовался'
  const timestamp = new Date(typeof ts === 'number' ? ts * 1000 : ts).getTime()
  if (!Number.isFinite(timestamp)) return '—'

  const days = Math.floor(Math.max(0, lastUsedNow.value - timestamp) / 86_400_000)
  if (days === 0) return 'В течение дня'

  let count = days
  let forms = { one: 'день', few: 'дня', many: 'дней', other: 'дня' }
  let singular = 'День назад'
  if (days >= 365) {
    count = Math.floor(days / 365)
    forms = { one: 'год', few: 'года', many: 'лет', other: 'года' }
    singular = 'Год назад'
  } else if (days >= 30) {
    count = Math.floor(days / 30)
    forms = { one: 'месяц', few: 'месяца', many: 'месяцев', other: 'месяца' }
    singular = 'Месяц назад'
  }
  return count === 1
    ? singular
    : `${count} ${forms[lastUsedPluralRules.select(count)]} назад`
}

function copyKey() {
  if (store.newKeyValue) {
    navigator.clipboard?.writeText(store.newKeyValue)
    emitToast({ text: 'Ключ скопирован в буфер обмена' })
  }
}

function closeReveal() {
  store.newKeyValue = null
}

async function handleCreate() {
  if (!newName.value) return
  try {
    await store.create(newName.value)
    creating.value = false
    newName.value = ''
    emitToast({ text: 'API key created' })
  } catch {
    emitToast({ text: 'Не удалось создать ключ', kind: 'error' })
  }
}

function cancelCreate() {
  creating.value = false
  newName.value = ''
}

async function toggleKey(k) {
  try {
    await store.toggle(k.id, !k.is_active)
    emitToast({ text: k.is_active ? 'Ключ активирован' : 'Ключ отозван' })
  } catch {
    emitToast({ text: 'Не удалось обновить ключ', kind: 'error' })
  }
}

async function doDelete() {
  if (!pendingDelete.value) return
  const name = pendingDelete.value.name
  try {
    await store.remove(pendingDelete.value.id)
    emitToast({ text: `Ключ «${name}» удалён` })
  } catch {
    emitToast({ text: 'Не удалось удалить', kind: 'error' })
  }
  pendingDelete.value = null
}

async function refresh() {
  await store.fetchKeys()
  emitToast(store.error ? { text: 'Не удалось обновить список', kind: 'error' } : { text: 'Список обновлён' })
}

useScreenData({
  key: 'api_keys',
  kinds: ['api_key'],
  hasData: () => store.keys.length > 0,
  load: async () => { await store.fetchKeys(); return !store.error },
})
</script>

<style scoped>
.api-key-create-actions { display: flex; gap: 8px; }
@media (max-width: 820px) {
  .api-keys-page { overflow-y: auto; }
  .az-page-head { flex-direction: column; align-items: stretch; }
  .az-page-head > :last-child { flex-wrap: wrap; }
  .az-table-card { flex-shrink: 0; min-height: 320px; }
  .api-keys-table { min-height: 240px !important; }
  .api-key-create { flex-direction: column; align-items: stretch !important; flex-shrink: 0; padding: 12px !important; gap: 10px !important; }
  .api-key-name { width: 100%; max-width: none !important; flex: none !important; }
  .api-key-create-actions { justify-content: flex-end; flex-direction: row-reverse; }
}
</style>
