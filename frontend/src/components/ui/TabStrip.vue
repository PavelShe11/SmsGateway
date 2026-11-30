<template>
  <div class="tabs-container">
    <button
      v-for="tab in tabs"
      :key="tab.id"
      :style="getTabStyle(tab)"
      @click="$emit('update:modelValue', tab.id)"
    >
      {{ tab.label }}
      <span
        v-if="tab.count != null"
        :style="{
          fontFamily: '\'JetBrains Mono\', monospace',
          fontSize: '11px',
          color: modelValue === tab.id ? '#FF6400' : 'var(--fg-disabled)'
        }"
      >
        {{ tab.count }}
      </span>
    </button>
    <CycleKeys v-if="tabs.length > 1" :ids="tabs.map(t => t.id)" :model-value="modelValue"
      style="order:99;margin-left:auto;padding:0 12px" @update:model-value="$emit('update:modelValue', $event)"/>
  </div>
</template>

<script setup>
import CycleKeys from '../hotkeys/CycleKeys.vue'

const props = defineProps({
  modelValue: { type: String, required: true },
  tabs: { type: Array, required: true },
})

defineEmits(['update:modelValue'])

function getTabStyle(tab) {
  const active = props.modelValue === tab.id

  return {
    height: '36px',
    padding: '0 14px',
    border: 'none',
    background: 'transparent',
    color: active ? '#FFFFFF' : 'var(--fg-muted)',
    fontFamily: 'inherit',
    fontSize: '13px',
    fontWeight: active ? 700 : 500,
    borderBottom: `2px solid ${active ? '#FF6400' : 'transparent'}`,
    marginBottom: '-1px',
    cursor: 'pointer',
    display: 'inline-flex',
    alignItems: 'center',
    gap: '6px',
    flexShrink: 0, // не даём табам сжиматься
  }
}
</script>

<style scoped>
.tabs-container {
  display: flex;
  flex-shrink: 0;
  border-bottom: 1px solid var(--border-sub);
  padding-left: 2px;
  align-items: center;
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
  white-space: nowrap;
}
.tabs-container::-webkit-scrollbar {
  display: none;
}
</style>