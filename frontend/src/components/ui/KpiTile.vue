<template>
  <div class="kpi-tile" :aria-busy="loading || null">
    <div class="kpi-label" style="display:flex;align-items:center;gap:6px;font-size:11px;font-weight:600;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.05em">
      <AppIcon v-if="icon" :name="icon" :size="12" color="currentColor" :stroke="1.6"/>
      <span>{{ label }}</span>
    </div>
    <div class="kpi-value" style="font-family:'JetBrains Mono',monospace;font-size:22px;font-weight:700;color:var(--fg);line-height:1;letter-spacing:-0.02em;font-feature-settings:'tnum';min-height:22px">
      <span v-if="loading" class="az-skel" style="width:56px;height:20px"/>
      <slot v-else name="value">{{ value }}</slot>
    </div>
    <!-- Строка занята всегда, даже пустая: высота плитки не зависит от того, есть ли подпись и идёт ли загрузка. -->
    <div class="kpi-detail" style="display:flex;align-items:center;gap:8px;height:14px;line-height:14px;font-size:11px;color:var(--fg-muted);font-weight:500;min-width:0;overflow:hidden;white-space:nowrap">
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

</script>

<style scoped>
.kpi-label,
.kpi-label > span,
.kpi-value,
.kpi-detail > span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.kpi-label > svg { flex-shrink: 0; }
.kpi-tile {
  position: relative;
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 14px 16px;
  min-height: 80px;
  min-width: 0;
  background: var(--bg-card);
  border: 1px solid var(--border-sub);
  border-radius: 10px;
}
@container device-summary (max-width: 400px) {
  .kpi-tile {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.3fr);
    column-gap: 12px;
    row-gap: 4px;
    padding: 10px 12px;
    min-height: 58px;
  }
  .kpi-label { grid-column: 1; }
  .kpi-detail { grid-column: 1; grid-row: 2; }
  .kpi-value {
    grid-column: 2;
    grid-row: 1 / 3;
    align-self: center;
    text-align: right;
    min-width: 0;
  }
}
</style>
