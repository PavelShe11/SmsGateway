<template>
  <section style="background:#121418;border:1px solid var(--border-sub);border-radius:12px;padding:12px;display:flex;flex-direction:column;gap:12px;min-width:0">
    <header style="display:flex;align-items:center;gap:10px;min-height:28px;padding:0 2px">
      <span :style="{ width: '26px', height: '26px', borderRadius: '7px', background: tint + '1F', color: tint, display: 'flex', alignItems: 'center', justifyContent: 'center', flexShrink: 0 }">
        <AppIcon :name="icon" :size="14" color="currentColor"/>
      </span>
      <span style="font-size:14px;font-weight:800;color:var(--fg);letter-spacing:-0.01em">{{ title }}</span>
      <span v-if="meta" style="font-family:'JetBrains Mono',monospace;font-size:11.5px;color:var(--fg-muted)">{{ meta }}</span>
      <span v-if="$slots.right" style="margin-left:auto"><slot name="right"/></span>
    </header>
    <slot/>
  </section>
</template>

<script setup>
import AppIcon from './AppIcon.vue'

defineProps({
  icon:  { type: String, required: true },
  tint:  { type: String, required: true }, // hex #RRGGBB — к нему дописывается alpha
  title: { type: String, required: true },
  meta:  { type: String, default: null },
})
</script>
