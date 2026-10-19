<template>
  <div :style="{ display:'flex', alignItems: italic ? 'baseline' : 'center', justifyContent:'space-between', padding:'0 0 8px', gap:'10px' }">
    <div v-if="italic" style="display:flex;align-items:baseline;gap:10px;flex:1;min-width:0">
      <span style="font-size:13px;font-style:italic;color:var(--fg-muted);font-weight:500;white-space:nowrap">{{ italic }}</span>
      <span v-if="$slots.default" style="font-size:20px;font-weight:900;color:var(--fg);letter-spacing:-0.02em">
        <slot/>
      </span>
    </div>
    <div v-else style="font-size:11px;font-weight:700;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em">
      <slot/>
    </div>
    <slot name="right"/>
  </div>
</template>

<script setup>
defineProps({
  italic: { type: String, default: null },
})
</script>
