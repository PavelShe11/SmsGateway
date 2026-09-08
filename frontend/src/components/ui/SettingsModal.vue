<template>
  <Teleport to="body">
    <Transition name="settings-fade" @after-leave="onAfterLeave">
      <div v-if="open" @click="$emit('close')" :style="overlayStyle">
        <div @click.stop :style="cardStyle">
          <div :style="headerStyle">
            <div style="display:flex;align-items:baseline;gap:8px">
              <span style="font-size:12px;font-style:italic;color:#666666;font-weight:500">настройки</span>
              <span style="font-size:18px;font-weight:900;color:#FFFFFF;letter-spacing:-0.02em">{{ activeTabTitle }}</span>
            </div>
            <button @click="$emit('close')" :style="closeBtnStyle"
              @mouseenter="e => { e.currentTarget.style.color = '#FFFFFF'; e.currentTarget.style.background = '#242424' }"
              @mouseleave="e => { e.currentTarget.style.color = '#666666'; e.currentTarget.style.background = '#161616' }">
              <AppIcon name="x" :size="14" color="currentColor"/>
            </button>
          </div>
          <TabStrip v-model="activeTab" :tabs="tabs" style="padding-left:16px"/>
          <BalancingScreen
            v-if="activeTab === 'balancing'"
            @changed="v => changes.balancing = v"
            @weights-changed="ok => changes.weights = ok === false ? null : 'Веса устройств: обновлены'"
            @defaults-changed="ok => changes.defaults = ok === false ? null : 'Настройки новых устройств: обновлены'"
          />
          <UnbindStrategyScreen v-else-if="activeTab === 'unbind'" @changed="v => changes.unbind = v"/>
          <DeviceDefaultsScreen v-else @changed="v => changes.defaults = v"/>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { ref, reactive, computed } from 'vue'
import AppIcon from './AppIcon.vue'
import TabStrip from './TabStrip.vue'
import BalancingScreen from '../balancing/BalancingScreen.vue'
import UnbindStrategyScreen from '../settings/UnbindStrategyScreen.vue'
import DeviceDefaultsScreen from '../settings/DeviceDefaultsScreen.vue'
import { emitToast } from '../../composables/useToast'

defineProps({
  open: { type: Boolean, default: false },
})

defineEmits(['close'])

const tabs = [
  { id: 'balancing', label: 'Балансировка', title: 'Балансировка устройств' },
  { id: 'unbind',    label: 'Отвязка',      title: 'Отвязка устройств' },
  { id: 'defaults',  label: 'Новые устройства', title: 'Настройки новых устройств' },
]
const activeTab = ref('balancing')
const activeTabTitle = computed(() => tabs.find(t => t.id === activeTab.value)?.title)

// Дочерние экраны сообщают о выборе через @changed вместо своего тоста — единственный
// сводный тост показывается после полного закрытия модалки (onAfterLeave), а не по
// каждому клику, иначе при переборе карточек всплывает стопка одинаковых уведомлений.
const changes = reactive({ balancing: null, weights: null, unbind: null, defaults: null })

function onAfterLeave() {
  const parts = [changes.balancing, changes.weights, changes.unbind, changes.defaults].filter(Boolean)
  if (parts.length) {
    emitToast({ text: ['Настройки сохранены', ...parts.map(p => `· ${p}`)].join('\n') })
  }
  changes.balancing = null
  changes.weights = null
  changes.unbind = null
  changes.defaults = null
}

const overlayStyle = {
  position: 'fixed',
  inset: 0,
  zIndex: 200,
  background: 'rgba(0,0,0,0.6)',
  backdropFilter: 'blur(2px)',
  WebkitBackdropFilter: 'blur(2px)',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
}

const cardStyle = {
  width: '820px',
  maxWidth: '94vw',
  height: '84vh',
  maxHeight: '880px',
  background: '#202020',
  border: '1px solid #2E2E2E',
  borderRadius: '16px',
  boxShadow: '0 28px 80px rgba(0,0,0,0.75)',
  display: 'flex',
  flexDirection: 'column',
  overflow: 'hidden',
}

const headerStyle = {
  padding: '14px 20px',
  borderBottom: '1px solid #242424',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'space-between',
  flexShrink: 0,
}

const closeBtnStyle = {
  width: '28px',
  height: '28px',
  border: 'none',
  background: '#161616',
  borderRadius: '8px',
  cursor: 'pointer',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  color: '#666666',
  flexShrink: 0,
  transition: 'background 80ms, color 80ms',
}
</script>

<style scoped>
.settings-fade-enter-active,
.settings-fade-leave-active {
  transition: opacity 140ms ease;
}
.settings-fade-enter-from,
.settings-fade-leave-to {
  opacity: 0;
}
</style>
