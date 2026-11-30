<template>
  <!-- Встаёт в карточку таблицы на место пагинации (в макете v9 — под карточкой): высоты равны, поэтому
       таблица не меняет размер и useFitRows не перезапрашивает страницу. Рамка толще пагинационной
       на 1px — на столько же меньше паддинг сверху. -->
  <div v-if="count > 0" style="display:flex;align-items:center;gap:8px;padding:7px 16px 8px;background:var(--bg-card);border-top:2px solid #FF6400;flex-shrink:0">
    <span :title="hotkeyTitle(count === total ? uiText.common.deselectAll : uiText.common.selectAll, 'ctx.all')" style="display:inline-flex;align-items:center;gap:6px">
      <BaseCheckbox
        :checked="count === total"
        :indeterminate="count > 0 && count < total"
        @click="count === total ? $emit('clear') : $emit('select-all')"
      />
      <KeyHint id="ctx.all"/>
    </span>
    <span style="font-size:13px;font-weight:700;color:var(--fg);margin-left:4px;white-space:nowrap">
      {{ count }} <span style="color:var(--fg-muted);font-weight:500">{{ uiText.common.of }} {{ total }}</span>
    </span>
    <span style="flex:1"/>
    <!-- на телефоне — одни иконки: с подписями три действия не влезают в строку -->
    <BaseButton
      v-for="(a, i) in actions"
      :key="i"
      :variant="a.danger ? 'destructiveSolid' : 'secondary'"
      size="sm"
      :icon="a.icon"
      :hotkey="BULK_HK[a.icon]"
      :aria-label="a.label"
      @click="a.onClick"
    >
      <span class="hide-mobile">{{ a.label }}</span>
    </BaseButton>
    <BaseButton variant="ghost" size="sm" hotkey="esc" @click="$emit('clear')">{{ uiText.controls.clearSelection }}</BaseButton>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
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
