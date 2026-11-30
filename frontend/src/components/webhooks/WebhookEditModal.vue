<template>
  <JbModal :open="open" :title="uiText.webhooks.editEvents" :width="600" @close="close">
    <div style="padding:18px;display:flex;flex-direction:column;gap:14px">
      <div style="font-size:12px;color:var(--fg-muted);word-break:break-all">{{ hook?.url }}</div>
      <div style="font-size:12px;color:var(--fg-muted)">{{ uiText.webhooks.pendingDeliveryNotice }}</div>
      <div style="display:grid;grid-template-columns:repeat(auto-fill,minmax(220px,1fr));gap:6px">
        <button v-for="event in WEBHOOK_EVENTS" :key="event.id" type="button" role="checkbox" :aria-checked="events.has(event.id)"
          :disabled="saving" style="display:flex;align-items:center;gap:10px;padding:8px 10px;border-radius:8px;border:1px solid var(--border-sub);background:var(--bg-card);color:var(--fg);cursor:pointer;text-align:left"
          @click="toggle(event.id)">
          <BaseCheckbox :checked="events.has(event.id)" @click="toggle(event.id)"/>
          {{ event.label }}
        </button>
      </div>
      <div v-if="error" role="alert" style="font-size:12px;color:var(--sem-error)">{{ error }}</div>
    </div>
    <div style="padding:12px 16px;border-top:1px solid var(--border-sub);display:flex;gap:8px;justify-content:flex-end">
      <BaseButton variant="secondary" hotkey="esc" :disabled="saving" @click="close">{{ uiText.common.cancel }}</BaseButton>
      <BaseButton variant="primary" hotkey="ctx.primary" :disabled="saving || events.size === 0" @click="save">{{ uiText.common.save }}</BaseButton>
    </div>
  </JbModal>
</template>
<script setup>
import { uiText } from '../../resources/uiText.js'
import { ref, watch } from 'vue'
import JbModal from '../ui/JbModal.vue'
import BaseButton from '../ui/BaseButton.vue'
import BaseCheckbox from '../ui/BaseCheckbox.vue'
import { useWebhooksStore, WEBHOOK_EVENTS } from '../../stores/webhooks'
import { emitToast } from '../../composables/useToast'
const props = defineProps({ open: Boolean, hook: { type: Object, default: null } })
const emit = defineEmits(['close'])
const store = useWebhooksStore()
const events = ref(new Set())
const saving = ref(false)
const error = ref('')
watch(() => props.open, (open) => {
  if (open) {
    events.value = new Set(props.hook?.events || [])
    error.value = ''
  }
}, { immediate: true })
function toggle(id) {
  if (saving.value) return
  const next = new Set(events.value)
  next.has(id) ? next.delete(id) : next.add(id)
  events.value = next
}
function close() {
  if (!saving.value) emit('close')
}
async function save() {
  if (saving.value || events.value.size === 0 || !props.hook) return
  saving.value = true
  error.value = ''
  try {
    await store.updateEvents(props.hook.id, [...events.value])
    emitToast({ text: uiText.webhooks.updated(props.hook.url) })
    emit('close')
  } catch (e) {
    error.value = uiText.webhooks.saveEventsFailed
  } finally {
    saving.value = false
  }
}
</script>
