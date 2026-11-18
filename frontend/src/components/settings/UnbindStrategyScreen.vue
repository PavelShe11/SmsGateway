<template>
  <div style="flex:1;display:flex;flex-direction:column;background:var(--bg-page);color:var(--fg);min-height:0">
    <div style="flex:1;overflow:auto;padding:20px;display:flex;flex-direction:column;gap:16px">

      <div v-if="loading" style="font-size:15px;color:var(--fg-muted)">{{ uiText.common.loading }}</div>

      <div v-else>
        <div style="font-size:15px;color:var(--fg);line-height:1.65;margin-bottom:14px">
          {{ uiText.settings.unbindStrategyDescription }}
        </div>
        <div class="strategy-grid">
          <button
            v-for="s in STRATS"
            :key="s.id"
            :disabled="saving"
            @click="handleSelect(s.id)"
            :style="strategyCardStyle(strategy === s.id)"
          >
            <AppIcon :name="s.icon" :size="18" :color="strategy === s.id ? '#FF6400' : 'var(--fg-muted)'"/>
            <div>
              <div :style="{ fontFamily: 'inherit', fontSize:'15px', fontWeight:700, color: strategy === s.id ? '#FF6400' : '#FFFFFF', marginBottom:'5px' }">{{ s.label }}</div>
              <div style="font-size:14px;color:var(--fg);line-height:1.65;text-align:left">{{ s.desc }}</div>
            </div>
          </button>
        </div>

        <div v-if="strategy === 'hold'" style="display:flex;align-items:flex-start;gap:12px;padding:14px 0;border-top:1px solid var(--border-sub);margin-top:14px;flex-wrap:wrap">
          <div style="flex:1 1 160px">
            <div style="font-size:15px;font-weight:600;color:var(--fg)">{{ uiText.settings.reassignOnAccountChange }}</div>
            <div style="font-size:14px;color:var(--fg-muted);margin-top:2px">{{ uiText.settings.reassignOnAccountChangeDescription }}</div>
          </div>
          <BaseToggle :modelValue="holdDegrade" :disabled="savingHoldDegrade" @update:modelValue="handleHoldDegradeToggle"/>
        </div>
      </div>

    </div>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { ref, onMounted } from 'vue'
import AppIcon from '../ui/AppIcon.vue'
import BaseToggle from '../ui/BaseToggle.vue'
import { getUserSettings, updateUnbindStrategy, updateHoldDegradeToReassign } from '../../api/user'
import { emitToast } from '../../composables/useToast'

const emit = defineEmits(['changed'])

const STRATS = [
  { id: 'reassign', label: uiText.common.reassign, icon: 'shuffle', desc: uiText.settings.reassignDescription },
  { id: 'cancel',   label: uiText.common.cancelOperation,   icon: 'ban',     desc: uiText.settings.cancelDescription },
  { id: 'hold',     label: uiText.common.hold,     icon: 'pause',   desc: uiText.settings.holdDescription },
]

const loading = ref(true)
const saving = ref(false)
const strategy = ref('reassign')
const holdDegrade = ref(true)
const savingHoldDegrade = ref(false)

onMounted(async () => {
  try {
    const res = await getUserSettings()
    strategy.value = res.data.unbind_pending_sms_strategy
    holdDegrade.value = res.data.hold_degrade_to_reassign
  } catch {
    emitToast({ text: uiText.settings.loadSettingsFailed })
  } finally {
    loading.value = false
  }
})

async function handleHoldDegradeToggle(enabled) {
  const prev = holdDegrade.value
  holdDegrade.value = enabled
  savingHoldDegrade.value = true
  try {
    await updateHoldDegradeToReassign(enabled)
  } catch {
    holdDegrade.value = prev
    emitToast({ text: uiText.settings.saveSettingFailed })
  } finally {
    savingHoldDegrade.value = false
  }
}

async function handleSelect(id) {
  if (id === strategy.value || saving.value) return
  const prev = strategy.value
  strategy.value = id
  saving.value = true
  try {
    await updateUnbindStrategy(id)
    emit('changed', uiText.settings.unbindStrategyUpdated(STRATS.find(s => s.id === id)?.label))
  } catch {
    strategy.value = prev
    emitToast({ text: uiText.settings.saveStrategyFailed })
  } finally {
    saving.value = false
  }
}

function strategyCardStyle(active) {
  return {
    padding: '16px',
    borderRadius: '12px',
    cursor: 'pointer',
    textAlign: 'left',
    fontFamily: 'inherit',
    background: active ? 'rgba(255,100,0,0.09)' : 'var(--bg-card)',
    border: `1.5px solid ${active ? '#FF6400' : 'var(--row-hover)'}`,
    display: 'flex',
    flexDirection: 'column',
    gap: '10px',
    transition: 'all 100ms',
  }
}
</script>

<style scoped>
.strategy-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 10px;
}
@media (max-width: 600px) {
  .strategy-grid { grid-template-columns: minmax(0, 1fr); }
}
</style>
