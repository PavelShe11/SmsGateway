<template>
  <div :style="tileStyle">
    <span v-if="gutter" :style="{
      position:'absolute',left:0,top:0,bottom:0,width:'3px',
      background: gutter,borderRadius:'4px 0 0 4px'
    }"/>
    <div style="display:flex;align-items:center;gap:6px;font-size:11px;font-weight:600;color:#8A9199;text-transform:uppercase;letter-spacing:0.06em">
      <AppIcon v-if="icon" :name="icon" :size="12" color="currentColor" :stroke="1.6"/>
      {{ label }}
    </div>
    <div style="font-family:'JetBrains Mono',monospace;font-size:24px;font-weight:400;color:#DCDCDC;line-height:1;letter-spacing:-0.01em;font-feature-settings:'tnum'">
      <slot name="value">{{ value }}</slot>
    </div>
    <div v-if="delta || sub" style="display:flex;align-items:center;gap:8px;font-size:11px;color:#8A9199;font-weight:500">
      <span v-if="delta" :style="{
        fontFamily:'\'JetBrains Mono\',monospace',
        color: delta.startsWith('+') ? '#6A8759' : delta.startsWith('-') ? '#FF6B68' : '#8A9199'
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
  gutter: { type: String, default: null },
  icon:   { type: String, default: null },
})

const tileStyle = {
  position: 'relative',
  display: 'flex',
  flexDirection: 'column',
  gap: '6px',
  padding: '12px 14px 12px 18px',
  minHeight: '78px',
  background: '#1E293B',
  border: '1px solid #2B313A',
  borderRadius: '4px',
}
</script>
