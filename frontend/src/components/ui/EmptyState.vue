<template>
  <div style="padding:24px;font-family:'JetBrains Mono',monospace;color:#666666;display:flex;flex-direction:column;gap:6px">
    <div style="font-size:13px;color:#DCDCDC">{{ text }}</div>
    <div v-if="hint" style="font-size:12px">{{ hint }}</div>
    <slot/>
  </div>
</template>

<script setup>
defineProps({
  text: { type: String, required: true },
  hint: { type: String, default: null },
})
</script>
