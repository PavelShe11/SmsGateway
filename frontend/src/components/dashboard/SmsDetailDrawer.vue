<template>
    <!-- Detail drawer -->
    <Transition name="sms-drawer">
      <div v-if="detail" @click="$emit('close')" style="position:absolute;inset:0;background:rgba(0,0,0,0.4);z-index:60;display:flex;justify-content:flex-end" class="sms-drawer-overlay">
        <div @click.stop :style="drawerStyle" class="sms-drawer-panel" data-hk-layer="drawer">
        <div style="padding:10px 14px;border-bottom:1px solid var(--border-sub);display:flex;align-items:center;justify-content:space-between">
          <div style="font-family:'JetBrains Mono',monospace;font-size:12px;color:var(--fg-muted)">{{ uiText.smsDetail.title(detail.id) }}</div>
          <span style="display:inline-flex;align-items:center;gap:6px">
            <KeyHint id="esc"/>
            <button @click="$emit('close')" :title="uiText.common.closeWithEscape" style="background:transparent;border:none;color:var(--fg-muted);cursor:pointer;padding:4px;display:inline-flex">
              <AppIcon name="x" :size="14" color="currentColor"/>
            </button>
          </span>
        </div>
        <div style="padding:14px;flex:1;overflow:auto;display:flex;flex-direction:column;gap:14px">
          <StatusChip :status="detail.status"/>
          <div>
            <div style="font-size:11px;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">{{ uiText.common.statusTime }}</div>
            <div style="font-family:'JetBrains Mono',monospace;color:var(--fg);font-size:13px;font-weight:600;margin-top:2px">{{ formatDate(detail.status_at) }}</div>
          </div>
          <div>
            <div style="font-size:11px;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">{{ uiText.common.phone }}</div>
            <div style="font-family:'JetBrains Mono',monospace;color:var(--fg);font-size:13px;margin-top:2px">{{ detail.correspondent_phone_number }}</div>
          </div>
          <div>
            <div style="font-size:11px;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">{{ uiText.common.messageText }}</div>
            <div style="font-size:13px;color:var(--fg);margin-top:4px;padding:8px;background:var(--bg-editor);border:1px solid var(--border-sub);border-radius:4px;line-height:1.5;white-space:pre-wrap">{{ detail.message }}</div>
          </div>
          <div style="display:grid;grid-template-columns:1fr 1fr;gap:10px">
            <div>
              <div style="font-size:11px;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">{{ uiText.common.device }}</div>
              <div style="font-size:12px;color:var(--fg);margin-top:2px">{{ deviceName(detail) || uiText.common.unavailable }}</div>
            </div>
            <div>
              <div style="font-size:11px;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">{{ uiText.common.sim }}</div>
              <div style="font-size:12px;color:var(--fg);margin-top:2px">{{ simSlot(detail) }}</div>
              <div v-if="simPhone(detail)" style="font-family:'JetBrains Mono',monospace;font-size:11px;color:var(--fg-muted);margin-top:1px">{{ simPhone(detail) }}</div>
            </div>
          </div>
          <div style="display:grid;grid-template-columns:1fr 1fr;gap:10px">
            <div>
              <div style="font-size:11px;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">{{ uiText.smsDetail.created }}</div>
              <div style="font-family:'JetBrains Mono',monospace;font-size:11px;color:var(--fg-muted);margin-top:2px">{{ formatDate(detail.created_at) }}</div>
            </div>
            <div>
              <div style="font-size:11px;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">{{ uiText.smsDetail.updated }}</div>
              <div style="font-family:'JetBrains Mono',monospace;font-size:11px;color:var(--fg-muted);margin-top:2px">{{ formatDate(detail.updated_at) }}</div>
            </div>
          </div>
          <div v-if="detail.error" style="padding:8px;background:rgba(232,64,64,0.08);border:1px solid color-mix(in srgb, var(--sem-error) 33%, transparent);border-radius:4px">
            <div style="font-size:11px;color:var(--sem-error);text-transform:uppercase;letter-spacing:0.06em;font-weight:600">{{ uiText.common.error }}</div>
            <div style="font-size:12px;color:var(--fg);margin-top:2px;font-family:'JetBrains Mono',monospace">{{ detail.error }}</div>
          </div>
        </div>
        <div class="sms-drawer-actions">
          <BaseButton v-if="detail.status === 'pending'" size="sm" variant="destructive" icon="ban" hotkey="ctx.pause" @click="$emit('cancel', detail); $emit('close')">{{ uiText.common.cancelOperation }}</BaseButton>
          <BaseButton size="sm" variant="secondary" icon="copy" hotkey="ctx.copy" @click="$emit('copy', detail)">{{ uiText.common.copy }}</BaseButton>
          <BaseButton size="sm" variant="destructive" icon="trash" hotkey="ctx.delete" @click="$emit('remove', detail); $emit('close')">{{ uiText.common.delete }}</BaseButton>
        </div>
        </div>
      </div>
    </Transition>
</template>

<style scoped>
.sms-drawer-panel { container-type: inline-size; }
.sms-drawer-actions { padding: 10px; border-top: 1px solid var(--border-sub); display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 6px; }
.sms-drawer-actions:has(> :nth-child(3)) { grid-template-columns: repeat(3, minmax(0, 1fr)); }
.sms-drawer-actions :deep(.az-kh) { display: none; }
@container (max-width: 350px) {
  .sms-drawer-actions:has(> :nth-child(3)) { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .sms-drawer-actions > :nth-child(3) { grid-column: 1 / -1; }
}
.sms-drawer-enter-active,
.sms-drawer-leave-active {
  transition: opacity 180ms ease;
}
.sms-drawer-enter-active .sms-drawer-panel,
.sms-drawer-leave-active .sms-drawer-panel {
  transition: transform 200ms cubic-bezier(0.2, 0.7, 0.3, 1);
}
.sms-drawer-enter-from,
.sms-drawer-leave-to {
  opacity: 0;
}
.sms-drawer-enter-from .sms-drawer-panel,
.sms-drawer-leave-to .sms-drawer-panel {
  transform: translateX(100%);
}
</style>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { useDevicesStore } from '../../stores/devices'
import KeyHint from '../hotkeys/KeyHint.vue'
import AppIcon from '../ui/AppIcon.vue'
import StatusChip from '../ui/StatusChip.vue'
import BaseButton from '../ui/BaseButton.vue'

defineProps({ detail: { type: Object, default: null } })
defineEmits(['close', 'cancel', 'copy', 'remove'])
const devicesStore = useDevicesStore()
const drawerStyle = { width: 'min(400px, 100%)', height: '100%', background: 'var(--bg-card)', borderLeft: '1px solid var(--border-str)', display: 'flex', flexDirection: 'column' }
function formatDate(ts) {
  if (!ts) return uiText.common.unavailable
  const date = new Date(typeof ts === 'number' ? ts * 1000 : ts)
  return date.toLocaleString('ru-RU', {
    year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit',
  })
}
function deviceName(r) {
  return r.device_took_name || devicesStore.devices.find(d => d.device_id === (r.device_took_id || r.requested_device_id))?.name || ''
}
function tookSim(r) {
  return devicesStore.devices.find(d => d.device_id === r.device_took_id)?.sim_list?.find(s => s.id === r.sim_took_id)
}
function simSlot(r) {
  if (r.sim_took_slot == null) return uiText.common.unavailable
  const operator = tookSim(r)?.operator
  return uiText.common.slotWithOperator(r.sim_took_slot, operator)
}
function simPhone(r) { return tookSim(r)?.phone_number || '' }
</script>
