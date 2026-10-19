<template>
  <div v-if="count > 0" style="display:flex;align-items:center;gap:8px;padding:8px 16px;background:var(--bg-card);border-top:2px solid #FF6400;flex-shrink:0">
    <span :title="hotkeyTitle(count === total ? 'Снять все' : 'Выбрать все', 'ctx.all')" style="display:inline-flex;align-items:center;gap:6px">
      <BaseCheckbox
        :checked="count === total"
        :indeterminate="count > 0 && count < total"
        @click="count === total ? $emit('clear') : $emit('select-all')"
      />
      <KeyHint id="ctx.all"/>
    </span>
    <span style="font-size:13px;font-weight:700;color:var(--fg);margin-left:4px">
      {{ count }} <span style="color:var(--fg-muted);font-weight:500">из {{ total }}</span>
    </span>
    <span style="flex:1"/>
    <BaseButton
      v-for="(a, i) in actions"
      :key="i"
      :variant="a.danger ? 'destructiveSolid' : 'secondary'"
      size="sm"
      :icon="a.icon"
      :hotkey="BULK_HK[a.icon]"
      @click="a.onClick"
    >
      {{ a.label }}
    </BaseButton>
    <BaseButton variant="ghost" size="sm" hotkey="esc" @click="$emit('clear')">Снять</BaseButton>
  </div>
</template>

<script setup>
import BaseCheckbox from './BaseCheckbox.vue'
import BaseButton from './BaseButton.vue'
import KeyHint from '../hotkeys/KeyHint.vue'
import { useHotkey, useEscLayer, hotkeyTitle } from '../../composables/hotkeys'

const props = defineProps({
  count:   { type: Number, required: true },
  total:   { type: Number, required: true },
  actions: { type: Array,  default: () => [] },
})

const emit = defineEmits(['select-all', 'clear'])

const BULK_HK = { trash: 'ctx.delete', unlink: 'ctx.delete', rotateCcw: 'ctx.retry', ban: 'ctx.pause', pause: 'ctx.pause', play: 'ctx.resume' }

useHotkey('ctx.all', () => (props.count === props.total ? emit('clear') : emit('select-all')), { enabled: () => props.total > 0 })
useEscLayer(() => props.count > 0, () => emit('clear'))
</script>
