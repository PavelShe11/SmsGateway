<template>
  <div style="flex:1;display:flex;flex-direction:column;background:var(--bg-page);color:var(--fg);min-height:0">
    <div style="flex:1;overflow:auto;padding:20px;display:flex;flex-direction:column;gap:16px">

      <div v-if="loading" style="font-size:15px;color:var(--fg-muted)">Загрузка...</div>

      <div v-else>
        <div style="font-size:15px;color:var(--fg);line-height:1.65;margin-bottom:14px">
          Что делать с ещё не отправленными SMS, когда устройство отвязывается от аккаунта
          или SIM физически покидает его (переезжает на другое устройство/аккаунт). Одна стратегия
          применяется и к устройствам, и к SIM.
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
            <div style="font-size:15px;font-weight:600;color:var(--fg)">Переназначать при смене аккаунта</div>
            <div style="font-size:14px;color:var(--fg-muted);margin-top:2px">Если устройство/SIM закрепится за другим аккаунтом — уйти через любое доступное вместо бессрочного ожидания.</div>
          </div>
          <BaseToggle :modelValue="holdDegrade" :disabled="savingHoldDegrade" @update:modelValue="handleHoldDegradeToggle"/>
        </div>
      </div>

    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import AppIcon from '../ui/AppIcon.vue'
import BaseToggle from '../ui/BaseToggle.vue'
import { getUserSettings, updateUnbindStrategy, updateHoldDegradeToReassign } from '../../api/user'
import { emitToast } from '../../composables/useToast'

const emit = defineEmits(['changed'])

const STRATS = [
  { id: 'reassign', label: 'Переназначить', icon: 'shuffle', desc: 'SMS сразу отвязывается от устройства и SIM — уйдёт через любое другое доступное.' },
  { id: 'cancel',   label: 'Отменить',   icon: 'ban',     desc: 'SMS сразу помечается отменённой, отправка не состоится.' },
  { id: 'hold',     label: 'Удерживать',     icon: 'pause',   desc: 'SMS удерживается за устройством/SIM и ждёт их возврата; уйдёт через другое доступное только если якорь окончательно перешёл к другому аккаунту.' },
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
    emitToast({ text: 'Не удалось загрузить настройки' })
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
    emitToast({ text: 'Не удалось сохранить настройку' })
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
    emit('changed', `Отвязка: ${STRATS.find(s => s.id === id)?.label}`)
  } catch {
    strategy.value = prev
    emitToast({ text: 'Не удалось сохранить стратегию' })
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
