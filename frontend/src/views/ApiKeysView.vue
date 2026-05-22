<template>
  <div style="flex:1;display:flex;flex-direction:column;background:#0F172A;color:#DCDCDC;min-height:0">

    <!-- Header -->
    <div style="padding:10px 16px;display:flex;align-items:center;justify-content:space-between;border-bottom:1px solid #2B313A">
      <div>
        <div style="font-size:11px;font-weight:700;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em">// api keys</div>
        <div style="font-size:11px;color:#8A9199;margin-top:2px">Use these to send SMS via the HTTP API.</div>
      </div>
      <div style="display:flex;align-items:center;gap:8px">
        <AutoRefreshControl storageKey="api-keys" @refresh="store.fetchKeys()"/>
        <BaseButton variant="primary" icon="plus" @click="creating = true" :disabled="creating">Generate key</BaseButton>
      </div>
    </div>

    <!-- Inline create -->
    <div v-if="creating" style="padding:10px 16px;border-bottom:1px solid #2B313A;background:rgba(56,189,248,0.04);display:flex;align-items:center;gap:8px">
      <AppIcon name="key" :size="14" color="#38BDF8"/>
      <BaseInput v-model="newName" placeholder="Key name" :style="{ flex: 1, maxWidth: '400px' }" @enter="handleCreate"/>
      <BaseButton variant="primary" :disabled="!newName" @click="handleCreate">Create</BaseButton>
      <BaseButton variant="secondary" @click="cancelCreate">Cancel</BaseButton>
    </div>

    <!-- Table -->
    <div style="flex:1;overflow:auto;background:#1B1F24">
      <EmptyState v-if="!store.keys.length"
        text="// no api keys"
        hint="Click ‘Generate key’ to create your first."/>
      <table v-else style="width:100%;border-collapse:collapse;font-family:inherit;font-size:12px">
        <thead>
          <tr style="background:#161A1F;position:sticky;top:0;z-index:1">
            <th :style="thStyle">NAME</th>
            <th :style="thStyle">KEY</th>
            <th :style="thStyle">STATE</th>
            <th :style="thStyle">CREATED</th>
            <th :style="thStyle">LAST USED</th>
            <th :style="{ ...thStyle, width: '100px' }"/>
          </tr>
        </thead>
        <tbody>
          <tr v-if="store.loading && !store.keys.length">
            <td colspan="6" style="padding:24px;text-align:center;color:#8A9199;font-family:'JetBrains Mono',monospace">// loading...</td>
          </tr>
          <tr v-for="k in store.keys" :key="k.id"
            @mouseenter="hovered = k.id" @mouseleave="hovered = null"
            :style="{ background: hovered === k.id ? '#2A2F36' : 'transparent' }">
            <td :style="tdStyle"><span style="font-weight:500;color:#DCDCDC">{{ k.name }}</span></td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', color: '#8A9199' }">{{ k.masked || 'sk_••••••••' }}</td>
            <td :style="tdStyle">
              <span :style="{ display:'inline-flex', alignItems:'center', gap:'4px', fontSize:'11px', color: k.is_active ? '#6A8759' : '#5C6370', fontWeight:600 }">
                <span :style="{ width:'6px', height:'6px', borderRadius:'50%', background: k.is_active ? '#6A8759' : '#5C6370' }"/>
                {{ k.is_active ? 'active' : 'revoked' }}
              </span>
            </td>
            <td :style="{ ...tdStyle, fontFamily: '\'JetBrains Mono\', monospace', fontSize: '11px', color: '#8A9199' }">{{ formatDate(k.created_at) }}</td>
            <td :style="{ ...tdStyle, fontSize: '11px', color: '#8A9199' }">{{ formatLastUsed(k.last_used_at) }}</td>
            <td :style="tdStyle">
              <div style="display:flex;gap:4px">
                <BaseButton variant="ghost" size="sm" :icon="k.is_active ? 'ban' : 'check'" @click="toggleKey(k)">
                  {{ k.is_active ? 'Revoke' : 'Activate' }}
                </BaseButton>
                <BaseButton variant="ghost" size="sm" icon="trash" @click="pendingDelete = k"/>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <!-- One-time reveal -->
    <JbModal :open="!!store.newKeyValue" title="// new api key" :width="520" @close="closeReveal">
      <div style="padding:18px">
        <div style="padding:10px;background:rgba(255,184,108,0.08);border:1px solid #CC783255;border-radius:4px;margin-bottom:14px">
          <div style="font-size:12px;color:#CC7832;font-weight:600;display:inline-flex;align-items:center;gap:5px;margin-bottom:4px">
            <AppIcon name="alertTriangle" :size="12" color="currentColor"/> Save this key now
          </div>
          <div style="font-size:12px;color:#DCDCDC;line-height:1.5">This is the only time you will see the full key. Store it somewhere safe — you will not be able to retrieve it again.</div>
        </div>
        <div style="font-size:11px;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em;font-weight:600;margin-bottom:6px">Key:</div>
        <div style="padding:12px;background:#1B1F24;border:1px solid #3C4250;border-radius:4px;font-family:'JetBrains Mono',monospace;font-size:13px;color:#38BDF8;word-break:break-all;line-height:1.6">{{ store.newKeyValue }}</div>
      </div>
      <div style="padding:10px 14px;border-top:1px solid #2B313A;display:flex;gap:8px;justify-content:flex-end">
        <BaseButton variant="secondary" icon="copy" @click="copyKey">Copy</BaseButton>
        <BaseButton variant="primary" @click="closeReveal">I have saved it</BaseButton>
      </div>
    </JbModal>

    <JbConfirm
      :open="!!pendingDelete"
      title="Delete API key?"
      :body="`Key «${pendingDelete?.name}» will stop working immediately and cannot be restored.`"
      confirm-label="Delete"
      destructive
      @cancel="pendingDelete = null"
      @confirm="doDelete"
    />
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useApiKeysStore } from '../stores/apiKeys'
import BaseButton from '../components/ui/BaseButton.vue'
import BaseInput from '../components/ui/BaseInput.vue'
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

const thStyle = {
  textAlign: 'left',
  padding: '6px 12px',
  height: '26px',
  fontSize: '10px',
  fontWeight: 600,
  color: '#8A9199',
  textTransform: 'uppercase',
  letterSpacing: '0.06em',
  borderBottom: '1px solid #2B313A',
  whiteSpace: 'nowrap',
}

const tdStyle = {
  padding: '6px 12px',
  borderBottom: '1px solid #2B313A',
  color: '#DCDCDC',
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
