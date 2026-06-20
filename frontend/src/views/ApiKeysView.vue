<template>
  <div style="flex:1;display:flex;flex-direction:column;background:#191919;color:#FFFFFF;min-height:0">

    <!-- Header -->
    <div style="padding:10px 16px;display:flex;align-items:center;justify-content:space-between;border-bottom:1px solid #242424">
      <div>
        <div style="font-size:11px;font-weight:700;color:#666666;text-transform:uppercase;letter-spacing:0.06em">api ключи</div>
        <div style="font-size:12px;color:#666666;margin-top:2px">Используйте для отправки SMS через HTTP API.</div>
      </div>
      <div style="display:flex;align-items:center;gap:8px">
        <AutoRefreshControl storageKey="api-keys" @refresh="store.fetchKeys()"/>
        <BaseButton variant="primary" icon="plus" @click="creating = true" :disabled="creating">Создать ключ</BaseButton>
      </div>
    </div>

    <!-- Inline create -->
    <div v-if="creating" style="padding:10px 16px;border-bottom:1px solid #242424;background:rgba(255,100,0,0.04);display:flex;align-items:center;gap:8px">
      <AppIcon name="key" :size="14" color="#FF6400"/>
      <BaseInput v-model="newName" placeholder="Key name" :style="{ flex: 1, maxWidth: '400px' }" @enter="handleCreate"/>
      <BaseButton variant="primary" :disabled="!newName" @click="handleCreate">Create</BaseButton>
      <BaseButton variant="secondary" @click="cancelCreate">Cancel</BaseButton>
    </div>

    <!-- Table -->
    <div style="flex:1;overflow:auto;background:#161616">
      <EmptyState v-if="!store.keys.length"
        text="// ещё нет ключей"
        hint="Нажмите «Создать ключ», чтобы создать первый."/>
      <table v-else style="width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
        <thead>
          <tr style="background:#141414;position:sticky;top:0;z-index:1">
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
        <tbody>
          <tr v-if="store.loading && !store.keys.length">
            <td colspan="7" style="padding:24px;text-align:center;color:#666666;font-family:'JetBrains Mono',monospace">// загрузка...</td>
          </tr>
          <tr v-for="k in store.keys" :key="k.id"
            @mouseenter="hovered = k.id" @mouseleave="hovered = null"
            :style="{ background: selected.has(k.id) ? 'rgba(255,100,0,0.07)' : (hovered === k.id ? '#242424' : 'transparent') }">
            <td :style="{ ...tdStyle, width: '32px', paddingRight: 0 }">
              <BaseCheckbox :checked="selected.has(k.id)" @click="toggleSel(k.id)"/>
            </td>
            <td :style="tdStyle"><span style="font-weight:500;color:#FFFFFF">{{ k.name }}</span></td>
            <td class="hide-mobile" :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: '#666666' }">{{ k.masked || 'sk_••••••••' }}</td>
            <td :style="tdStyle">
              <span :style="{ display:'inline-flex', alignItems:'center', gap:'4px', fontSize:'11px', color: k.is_active ? '#3ECF6A' : '#3A3A3A', fontWeight:600 }">
                <span :style="{ width:'6px', height:'6px', borderRadius:'50%', background: k.is_active ? '#3ECF6A' : '#3A3A3A' }"/>
                {{ k.is_active ? 'активен' : 'отозван' }}
              </span>
            </td>
            <td class="hide-mobile" :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#666666' }">{{ formatDate(k.created_at) }}</td>
            <td class="hide-mobile" :style="{ ...tdStyle, fontSize: '11px', color: '#666666' }">{{ formatLastUsed(k.last_used_at) }}</td>
            <td :style="tdStyle">
              <div style="display:flex;gap:4px">
                <BaseButton variant="ghost" size="sm" :icon="k.is_active ? 'ban' : 'check'" @click="toggleKey(k)">
                  {{ k.is_active ? 'Отозвать' : 'Активировать' }}
                </BaseButton>
                <BaseButton variant="ghost" size="sm" icon="trash" @click="pendingDelete = k"/>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- Bulk actions -->
    <BulkBar
      :count="selected.size"
      :total="store.keys.length"
      :actions="bulkActions"
      @select-all="selectAll"
      @clear="clearSel"
    />

    <!-- One-time reveal -->
    <JbModal :open="!!store.newKeyValue" title="Новый API ключ" :width="520" @close="closeReveal">
      <div style="padding:18px">
        <div style="padding:10px;background:rgba(255,184,108,0.08);border:1px solid #F59E0B55;border-radius:10px;margin-bottom:14px">
          <div style="font-size:12px;color:#F59E0B;font-weight:600;display:inline-flex;align-items:center;gap:5px;margin-bottom:4px">
            <AppIcon name="alertTriangle" :size="12" color="currentColor"/> Сохраните ключ сейчас
          </div>
          <div style="font-size:12px;color:#FFFFFF;line-height:1.5">Ключ показывается только один раз. Сохраните его в безопасном месте — восстановить его потом будет невозможно.</div>
        </div>
        <div style="font-size:11px;color:#666666;text-transform:uppercase;letter-spacing:0.06em;font-weight:600;margin-bottom:6px">Ключ:</div>
        <div style="padding:12px;background:#161616;border:1px solid #2E2E2E;border-radius:10px;font-family:'JetBrains Mono',monospace;font-size:13px;color:#FF6400;word-break:break-all;line-height:1.6">{{ store.newKeyValue }}</div>
      </div>
      <div style="padding:10px 14px;border-top:1px solid #242424;display:flex;gap:8px;justify-content:flex-end">
        <BaseButton variant="secondary" icon="copy" @click="copyKey">Копировать</BaseButton>
        <BaseButton variant="primary" @click="closeReveal">Сохранил</BaseButton>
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
import { ref, computed, onMounted } from 'vue'
import { useApiKeysStore } from '../stores/apiKeys'
import BaseButton from '../components/ui/BaseButton.vue'
import BaseInput from '../components/ui/BaseInput.vue'
import BaseCheckbox from '../components/ui/BaseCheckbox.vue'
import BulkBar from '../components/ui/BulkBar.vue'
import EmptyState from '../components/ui/EmptyState.vue'
import JbModal from '../components/ui/JbModal.vue'
import JbConfirm from '../components/ui/JbConfirm.vue'
import AppIcon from '../components/ui/AppIcon.vue'
import AutoRefreshControl from '../components/ui/AutoRefreshControl.vue'
import { emitToast } from '../composables/useToast'

const store = useApiKeysStore()

const creating = ref(false)
const newName = ref('')
const hovered = ref(null)
const pendingDelete = ref(null)
const selected = ref(new Set())

function toggleSel(id) {
  const next = new Set(selected.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selected.value = next
}
function selectAll() {
  selected.value = new Set(store.keys.map(k => k.id))
}
function clearSel() {
  selected.value = new Set()
}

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

function formatDate(ts) {
  if (!ts) return '—'
  return new Date(typeof ts === 'number' ? ts * 1000 : ts).toLocaleDateString('ru-RU', { year: 'numeric', month: '2-digit', day: '2-digit' })
}

function formatLastUsed(ts) {
  if (!ts) return 'never'
  return formatDate(ts)
}

function copyKey() {
  if (store.newKeyValue) {
    navigator.clipboard?.writeText(store.newKeyValue)
    emitToast({ text: 'Key copied to clipboard' })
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
    emitToast({ text: 'Failed to create key', kind: 'error' })
  }
}

function cancelCreate() {
  creating.value = false
  newName.value = ''
}

async function toggleKey(k) {
  try {
    await store.toggle(k.id, !k.is_active)
    emitToast({ text: !k.is_active ? 'Key activated' : 'Key revoked' })
  } catch {
    emitToast({ text: 'Failed to update key', kind: 'error' })
  }
}

async function doDelete() {
  if (!pendingDelete.value) return
  const name = pendingDelete.value.name
  try {
    await store.remove(pendingDelete.value.id)
    emitToast({ text: `Key «${name}» deleted` })
  } catch {
    emitToast({ text: 'Failed to delete', kind: 'error' })
  }
  pendingDelete.value = null
}

onMounted(() => store.fetchKeys())
</script>
