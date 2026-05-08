<template>
  <div style="display:flex;border-bottom:1px solid #2B313A;padding-left:4px">
    <button
      v-for="tab in tabs"
      :key="tab.id"
      :style="getTabStyle(tab)"
      @click="$emit('update:modelValue', tab.id)"
    >
      {{ tab.label }}
      <span v-if="tab.count != null" :style="{
        fontFamily:'\'JetBrains Mono\',monospace',fontSize:'11px',
        color: modelValue === tab.id ? '#38BDF8' : '#5C6370'
      }">{{ tab.count }}</span>
    </button>
  </div>
</template>

<script setup>
const props = defineProps({
  modelValue: { type: String, required: true },
  tabs:       { type: Array, required: true }, // [{ id, label, count? }]
})

defineEmits(['update:modelValue'])

function getTabStyle(tab) {
  const active = props.modelValue === tab.id
  return {
    height: '32px',
    padding: '0 12px',
    border: 'none',
    background: 'transparent',
    color: active ? '#DCDCDC' : '#8A9199',
    fontFamily: 'inherit',
    fontSize: '12px',
    fontWeight: 600,
    borderBottom: `2px solid ${active ? '#38BDF8' : 'transparent'}`,
    marginBottom: '-1px',
    cursor: 'pointer',
    display: 'inline-flex',
    alignItems: 'center',
    gap: '6px',
  }
}
</script>
