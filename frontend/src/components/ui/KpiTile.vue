<template>
  <div :style="tileStyle" :aria-busy="loading || null">
    <div style="display:flex;align-items:center;gap:6px;font-size:11px;font-weight:600;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.05em">
      <AppIcon v-if="icon" :name="icon" :size="12" color="currentColor" :stroke="1.6"/>
      {{ label }}
    </div>
    <div style="font-family:'JetBrains Mono',monospace;font-size:22px;font-weight:700;color:var(--fg);line-height:1;letter-spacing:-0.02em;font-feature-settings:'tnum'">
      <span v-if="loading" class="az-skel" style="width:56px;height:20px"/>
      <slot v-else name="value">{{ value }}</slot>
    </div>
    <div v-if="loading" style="display:flex;align-items:center;height:14px"><span class="az-skel" style="width:72px"/></div>
    <div v-else-if="delta || sub" style="display:flex;align-items:center;gap:8px;font-size:11px;color:var(--fg-muted);font-weight:500">
      <span v-if="delta" style="font-family:'JetBrains Mono',monospace;color:var(--sem-success)">{{ delta }}</span>
      <span v-if="sub">{{ sub }}</span>
    </div>
  </div>
</template>

<script setup>
import AppIcon from './AppIcon.vue'

defineProps({
  label:  { type: String, required: true },
  value:  { type: [String, Number], required: true },
  delta:  { type: String, default: null },
  sub:    { type: String, default: null },
  icon:   { type: String, default: null },
  // Скелетон вместо числа и подписи; размер плитки не меняется.
  loading: { type: Boolean, default: false },
})

const tileStyle = {
  position: 'relative',
  display: 'flex',
  flexDirection: 'column',
  gap: '6px',
  padding: '14px 16px',
  minHeight: '80px',
  background: 'var(--bg-card)',
  border: '1px solid var(--border-sub)',
  borderRadius: '10px',
}
</script>
