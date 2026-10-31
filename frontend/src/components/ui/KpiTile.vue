<template>
  <div :style="tileStyle" :aria-busy="loading || null">
    <div style="display:flex;align-items:center;gap:6px;font-size:11px;font-weight:600;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.05em">
      <AppIcon v-if="icon" :name="icon" :size="12" color="currentColor" :stroke="1.6"/>
      {{ label }}
    </div>
    <div style="font-family:'JetBrains Mono',monospace;font-size:22px;font-weight:700;color:var(--fg);line-height:1;letter-spacing:-0.02em;font-feature-settings:'tnum';height:22px;white-space:nowrap">
      <span v-if="loading" class="az-skel" style="width:56px;height:20px"/>
      <slot v-else name="value">{{ value }}</slot>
    </div>
    <!-- Строка занята всегда, даже пустая: высота плитки не зависит от того, есть ли подпись и идёт ли загрузка. -->
    <div style="display:flex;align-items:center;gap:8px;height:14px;line-height:14px;font-size:11px;color:var(--fg-muted);font-weight:500;min-width:0;overflow:hidden;white-space:nowrap">
      <template v-if="loading"><span v-if="delta || sub" class="az-skel" style="width:72px"/></template>
      <template v-else>
        <span v-if="delta" :style="{ fontFamily: '\'JetBrains Mono\',monospace', color: deltaMuted ? 'var(--fg-muted)' : 'var(--sem-success)' }">{{ delta }}</span>
        <span v-if="sub" style="overflow:hidden;text-overflow:ellipsis">{{ sub }}</span>
      </template>
    </div>
  </div>
</template>

<script setup>
import AppIcon from './AppIcon.vue'

defineProps({
  label:  { type: String, required: true },
  value:  { type: [String, Number], required: true },
  delta:  { type: String, default: null },
  // Нулевая дельта рисуется серой, а не зелёной.
  deltaMuted: { type: Boolean, default: false },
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
  minWidth: 0,
  background: 'var(--bg-card)',
  border: '1px solid var(--border-sub)',
  borderRadius: '10px',
}
</script>
