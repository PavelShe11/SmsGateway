<template>
  <div style="padding:24px;font-family:'JetBrains Mono',monospace;color:var(--fg-muted);display:flex;flex-direction:column;gap:6px">
    <template v-if="unreachable">
      <div style="font-size:13px;color:var(--fg)">{{ uiText.controls.serverUnreachable }}</div>
      <div style="font-size:12px">{{ uiText.controls.reloadLater }}</div>
    </template>
    <template v-else>
      <div style="font-size:13px;color:var(--fg)">{{ text }}</div>
      <div v-if="hint" style="font-size:12px">{{ hint }}</div>
      <slot/>
    </template>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { computed } from 'vue'
import { serverUnreachable } from '../../api/client'

const props = defineProps({
  text: { type: String, required: true },
  hint: { type: String, default: null },
  // hasData — данные загружены, а пусто из-за локального фильтра: причина не в сервере,
  // и заглушку «нет соединения» показывать нельзя.
  hasData: { type: Boolean, default: false },
})

const unreachable = computed(() => serverUnreachable.value && !props.hasData)
</script>
