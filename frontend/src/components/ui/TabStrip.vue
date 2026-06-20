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
          color: modelValue === tab.id ? '#FF6400' : '#3A3A3A'
        }"
      >
        {{ tab.count }}
      </span>
    </button>
  </div>
</template>

<script setup>
const props = defineProps({
  modelValue: { type: String, required: true },
  tabs: { type: Array, required: true },
})

defineEmits(['update:modelValue'])

function getTabStyle(tab) {
  const active = props.modelValue === tab.id

  return {
    height: '36px',
    padding: '0 12px',
    border: 'none',
    background: 'transparent',
    color: active ? '#FFFFFF' : '#666666',
    fontFamily: 'inherit',
    fontSize: '13px',
    fontWeight: 600,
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
  border-bottom: 1px solid #242424;
  padding-left: 4px;
  overflow-x: auto;
  overflow-y: hidden;
  scrollbar-width: none;
  white-space: nowrap;
}
.tabs-container::-webkit-scrollbar {
  display: none;
}
</style>