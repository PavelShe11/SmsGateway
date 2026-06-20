<template>
  <div :style="tileStyle">
    <div style="display:flex;align-items:center;gap:6px;font-size:11px;font-weight:600;color:#666666;text-transform:uppercase;letter-spacing:0.06em">
      <AppIcon v-if="icon" :name="icon" :size="12" color="currentColor" :stroke="1.6"/>
      {{ label }}
    </div>
    <div style="font-family:'JetBrains Mono',monospace;font-size:22px;font-weight:700;color:#FFFFFF;line-height:1;letter-spacing:-0.02em;font-feature-settings:'tnum'">
      <slot name="value">{{ value }}</slot>
    </div>
    <div v-if="delta || sub" style="display:flex;align-items:center;gap:8px;font-size:11px;color:#666666;font-weight:500">
      <span v-if="delta" :style="{
        fontFamily:'\'JetBrains Mono\',monospace',
        color: delta.startsWith('+') ? '#3ECF6A' : delta.startsWith('-') ? '#E84040' : '#666666'
      }">{{ delta }}</span>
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
  gutter: { type: String, default: null }, // kept for backwards compat, not rendered
  icon:   { type: String, default: null },
})

const tileStyle = {
  position: 'relative',
  display: 'flex',
  flexDirection: 'column',
  gap: '6px',
  padding: '14px 16px',
  minHeight: '80px',
  background: '#202020',
  border: '1px solid #242424',
  borderRadius: '10px',
}
</script>
