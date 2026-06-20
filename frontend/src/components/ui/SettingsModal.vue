<template>
  <Teleport to="body">
    <Transition name="settings-fade">
      <div v-if="open" @click="$emit('close')" :style="overlayStyle">
        <div @click.stop :style="cardStyle">
          <div :style="headerStyle">
            <div style="display:flex;align-items:baseline;gap:8px">
              <span style="font-size:12px;font-style:italic;color:#666666;font-weight:500">настройки</span>
              <span style="font-size:18px;font-weight:900;color:#FFFFFF;letter-spacing:-0.02em">Балансировка устройств</span>
            </div>
            <button @click="$emit('close')" :style="closeBtnStyle"
              @mouseenter="e => { e.currentTarget.style.color = '#FFFFFF'; e.currentTarget.style.background = '#242424' }"
              @mouseleave="e => { e.currentTarget.style.color = '#666666'; e.currentTarget.style.background = '#161616' }">
              <AppIcon name="x" :size="14" color="currentColor"/>
            </button>
          </div>
          <BalancingScreen/>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import AppIcon from './AppIcon.vue'
import BalancingScreen from '../balancing/BalancingScreen.vue'

defineProps({
  open: { type: Boolean, default: false },
})

defineEmits(['close'])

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
