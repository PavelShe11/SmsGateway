<template>
  <div style="flex:1;display:flex;flex-direction:column;background:#191919;color:#FFFFFF;min-height:0">
    <div style="flex:1;overflow:auto;padding:20px;display:flex;flex-direction:column;gap:16px">

      <div v-if="loading" style="font-size:13px;color:#666666">Загрузка...</div>

      <div v-else>
        <SectionHead italic="стратегия">Отвязка устройств и SIM</SectionHead>
        <div style="font-size:13px;color:#666666;line-height:1.55;margin-bottom:14px">
          Что делать с ещё не отправленными (pending) SMS, когда устройство отвязывается от аккаунта
          или SIM физически покидает его (переезжает на другое устройство/аккаунт). Одна стратегия
          применяется и к устройствам, и к SIM.
        </div>
        <div style="display:grid;grid-template-columns:repeat(3,1fr);gap:10px">
          <button
            v-for="s in STRATS"
            :key="s.id"
            :disabled="saving"
            @click="handleSelect(s.id)"
            :style="strategyCardStyle(strategy === s.id)"
          >
            <AppIcon :name="s.icon" :size="18" :color="strategy === s.id ? '#FF6400' : '#666666'"/>
            <div>
              <div :style="{ fontFamily: '\'JetBrains Mono\', monospace', fontSize:'13px', fontWeight:700, color: strategy === s.id ? '#FF6400' : '#FFFFFF', marginBottom:'5px' }">{{ s.label }}</div>
              <div style="font-size:12px;color:#666666;line-height:1.55;text-align:left">{{ s.desc }}</div>
            </div>
          </button>
        </div>
      </div>

    </div>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import SectionHead from '../ui/SectionHead.vue'
import AppIcon from '../ui/AppIcon.vue'
import { getUserSettings, updateUnbindStrategy } from '../../api/user'
import { emitToast } from '../../composables/useToast'

const emit = defineEmits(['changed'])

const STRATS = [
  { id: 'reassign', label: 'Reassign', icon: 'shuffle', desc: 'SMS сразу отвязывается от устройства и SIM — уйдёт через любое другое доступное.' },
  { id: 'cancel',   label: 'Cancel',   icon: 'ban',     desc: 'SMS сразу помечается отменённой (canceled), отправка не состоится.' },
  { id: 'hold',     label: 'Hold',     icon: 'pause',   desc: 'Ссылка на устройство/SIM сохраняется для истории, но SMS всё равно уйдёт через любое доступное.' },
]

const loading = ref(true)
const saving = ref(false)
const strategy = ref('reassign')

onMounted(async () => {
  try {
    const res = await getUserSettings()
    strategy.value = res.data.unbind_pending_sms_strategy
  } catch {
    emitToast({ text: 'Не удалось загрузить настройки' })
  } finally {
    loading.value = false
  }
})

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
    background: active ? 'rgba(255,100,0,0.09)' : '#202020',
    border: `1.5px solid ${active ? '#FF6400' : '#242424'}`,
    display: 'flex',
    flexDirection: 'column',
    gap: '10px',
    transition: 'all 100ms',
  }
}
</script>
