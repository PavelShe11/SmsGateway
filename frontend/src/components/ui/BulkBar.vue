<template>
  <div v-if="count > 0" style="display:flex;align-items:center;gap:8px;padding:8px 16px;background:#202020;border-top:2px solid #FF6400;flex-shrink:0">
    <BaseCheckbox
      :checked="count === total"
      :indeterminate="count > 0 && count < total"
      @click="count === total ? $emit('clear') : $emit('select-all')"
    />
    <span style="font-size:13px;font-weight:700;color:#FFFFFF;margin-left:4px">
      {{ count }} <span style="color:#666666;font-weight:500">из {{ total }}</span>
    </span>
    <span style="flex:1"/>
    <BaseButton
      v-for="(a, i) in actions"
      :key="i"
      :variant="a.danger ? 'destructiveSolid' : 'secondary'"
      size="sm"
      :icon="a.icon"
      @click="a.onClick"
    >
      {{ a.label }}
    </BaseButton>
    <BaseButton variant="ghost" size="sm" @click="$emit('clear')">Снять</BaseButton>
  </div>
</template>

<script setup>
import BaseCheckbox from './BaseCheckbox.vue'
import BaseButton from './BaseButton.vue'

defineProps({
  count:   { type: Number, required: true },
  total:   { type: Number, required: true },
  actions: { type: Array,  default: () => [] },
})

defineEmits(['select-all', 'clear'])
</script>
