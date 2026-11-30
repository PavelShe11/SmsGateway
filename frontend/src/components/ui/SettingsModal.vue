<template>
  <Teleport to="body">
    <Transition name="settings-fade" @after-leave="onAfterLeave">
      <div v-if="open" @click="$emit('close')" :style="overlayStyle">
        <div @click.stop :style="cardStyle" class="settings-card" data-hk-layer="modal">
          <div :style="headerStyle" class="settings-header">
            <div class="settings-title">
              <span style="font-size:14px;font-style:normal;color:var(--fg-muted);font-weight:500">{{ uiText.settings.heading }}</span>
              <span style="font-size:18px;font-weight:900;color:var(--fg);letter-spacing:-0.02em">{{ activeTabTitle }}</span>
            </div>
            <span style="display:inline-flex;align-items:center;gap:6px">
            <KeyHint id="esc"/>
            <button @click="$emit('close')" :style="closeBtnStyle" :title="uiText.common.closeWithEscape"
              @mouseenter="e => { e.currentTarget.style.color = '#FFFFFF'; e.currentTarget.style.background = 'var(--row-hover)' }"
              @mouseleave="e => { e.currentTarget.style.color = 'var(--fg-muted)'; e.currentTarget.style.background = 'var(--bg-editor)' }">
              <AppIcon name="x" :size="14" color="currentColor"/>
            </button>
            </span>
          </div>
          <TabStrip class="settings-tabs" v-model="activeTab" :tabs="tabs" style="padding-left:16px"/>
          <div class="settings-body" :style="bodyStyle">
            <div ref="innerEl" :key="activeTab" :style="innerStyle">
              <BalancingScreen
                v-if="activeTab === 'balancing'"
                @changed="v => changes.balancing = v"
                @weights-changed="ok => changes.weights = ok === false ? null : uiText.settings.weightsUpdated"
                @defaults-changed="ok => changes.defaults = ok === false ? null : uiText.settings.deviceDefaultsUpdated"
              />
              <UnbindStrategyScreen v-else-if="activeTab === 'unbind'" @changed="v => changes.unbind = v"/>
              <DeviceDefaultsScreen v-else @changed="v => changes.defaults = v"/>
            </div>
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import { ref, reactive, computed, watch, onBeforeUnmount } from 'vue'
import AppIcon from './AppIcon.vue'
import TabStrip from './TabStrip.vue'
import BalancingScreen from '../balancing/BalancingScreen.vue'
import UnbindStrategyScreen from '../settings/UnbindStrategyScreen.vue'
import DeviceDefaultsScreen from '../settings/DeviceDefaultsScreen.vue'
import KeyHint from '../hotkeys/KeyHint.vue'
import { useEscLayer } from '../../composables/hotkeys'
import { emitToast } from '../../composables/useToast'

const props = defineProps({
  open: { type: Boolean, default: false },
})

const emit = defineEmits(['close'])
useEscLayer(() => props.open, () => emit('close'), { modal: true })

const tabs = [
  { id: 'balancing', label: uiText.settings.balancing, title: uiText.settings.balancingTitle },
  { id: 'unbind',    label: uiText.settings.unbind,      title: uiText.settings.unbindTitle },
  { id: 'defaults',  label: uiText.settings.deviceDefaults, title: uiText.settings.deviceDefaultsTitle },
]
const activeTab = ref('balancing')
const activeTabTitle = computed(() => tabs.find(t => t.id === activeTab.value)?.title)

// Дочерние экраны сообщают о выборе через @changed вместо своего тоста — единственный
// сводный тост показывается после полного закрытия модалки (onAfterLeave), а не по
// каждому клику, иначе при переборе карточек всплывает стопка одинаковых уведомлений.
const changes = reactive({ balancing: null, weights: null, unbind: null, defaults: null })

// Высота окна следует за содержимым: ResizeObserver ловит смену вкладки и подгрузку данных,
// transition по height с пружинной кривой плавно доводит окно до нового размера.
const SPRING = 'linear(0, 0.021 2.5%, 0.0745 5%, 0.1486 7.5%, 0.2342 10%, 0.3245 12.5%, 0.4145 15%, 0.5007 17.5%, 0.5808 20%, 0.6535 22.5%, 0.7181 25%, 0.7745 27.5%, 0.8229 30%, 0.8638 32.5%, 0.8979 35%, 0.9257 37.5%, 0.9482 40%, 0.966 42.5%, 0.9797 45%, 0.9902 47.5%, 0.9979 50%, 1.0034 52.5%, 1.0071 55%, 1.0094 57.5%, 1.0106 60%, 1.0111 62.5%, 1.011 65%, 1.0104 67.5%, 1.0097 70%, 1.0087 72.5%, 1.0077 75%, 1.0067 77.5%, 1.0058 80%, 1.0049 82.5%, 1.004 85%, 1.0033 87.5%, 1.0026 90%, 1.0021 92.5%, 1.0016 95%, 1.0012 97.5%, 1)'
const innerEl = ref(null)
const bodyH = ref(null)

function measure() {
  const nh = innerEl.value?.offsetHeight
  if (nh == null) return
  bodyH.value = nh
}
const ro = new ResizeObserver(measure)
watch(innerEl, (el, prev) => {
  if (prev) ro.unobserve(prev)
  if (el) { ro.observe(el); measure() }
}, { flush: 'post' })
onBeforeUnmount(() => ro.disconnect())

const bodyStyle = computed(() => ({
  height: bodyH.value != null ? bodyH.value + 'px' : 'auto',
  overflowY: 'auto',
  overflowX: 'hidden',
  background: 'var(--bg-page)',
  transition: `height 720ms ${SPRING}`,
  contain: 'layout paint',
}))
const innerStyle = { animation: `az-tab-in 600ms ${SPRING} both` }

function onAfterLeave() {
  bodyH.value = null
  const parts = [changes.balancing, changes.weights, changes.unbind, changes.defaults].filter(Boolean)
  if (parts.length) {
    emitToast({ text: [uiText.settings.settingsSaved, ...parts.map(p => `· ${p}`)].join('\n') })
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
  background: 'var(--bg-card)',
  border: '1px solid var(--border-str)',
  boxShadow: '0 28px 80px rgba(0,0,0,0.75)',
  display: 'flex',
  flexDirection: 'column',
  overflow: 'hidden',
  willChange: 'transform',
}

const headerStyle = {
  padding: '14px 20px',
  borderBottom: '1px solid var(--border-sub)',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'space-between',
  flexShrink: 0,
}

const closeBtnStyle = {
  width: '28px',
  height: '28px',
  border: 'none',
  background: 'var(--bg-editor)',
  borderRadius: '6px',
  cursor: 'pointer',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  color: 'var(--fg-muted)',
  flexShrink: 0,
  transition: 'background 80ms, color 80ms',
}
</script>

<style scoped>
.settings-card {
  width: 820px;
  max-width: 94vw;
  max-height: 88dvh;
  border-radius: 12px;
}
.settings-tabs :deep(button) { font-size: 14px !important; }
.settings-title {
  display: flex;
  align-items: baseline;
  gap: 8px;
  min-width: 0;
}
.settings-body {
  min-height: 0;
  scrollbar-gutter: stable;
  overscroll-behavior-y: contain;
}
@media (max-width: 600px) {
  .settings-card {
    width: 100%;
    max-width: 100%;
    height: 100dvh;
    max-height: 100dvh;
    border-radius: 0;
    box-sizing: border-box;
    padding-top: env(safe-area-inset-top);
    padding-bottom: env(safe-area-inset-bottom);
  }
  .settings-title {
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
  }
  .settings-header { gap: 12px; }
  .settings-header button { min-width: 44px; min-height: 44px; }
  .settings-tabs :deep(button) { min-height: 44px; }
  .settings-body :deep(input[type="number"]) { font-size: 16px !important; }
  .settings-body {
    flex: 1;
    max-height: none;
  }
}

.settings-fade-enter-active,
.settings-fade-leave-active {
  transition: opacity 140ms ease;
}
.settings-fade-enter-from,
.settings-fade-leave-to {
  opacity: 0;
}
.settings-fade-enter-active .settings-card {
  animation: az-pop 680ms linear(0, 0.021 2.5%, 0.0745 5%, 0.1486 7.5%, 0.2342 10%, 0.3245 12.5%, 0.4145 15%, 0.5007 17.5%, 0.5808 20%, 0.6535 22.5%, 0.7181 25%, 0.7745 27.5%, 0.8229 30%, 0.8638 32.5%, 0.8979 35%, 0.9257 37.5%, 0.9482 40%, 0.966 42.5%, 0.9797 45%, 0.9902 47.5%, 0.9979 50%, 1.0034 52.5%, 1.0071 55%, 1.0094 57.5%, 1.0106 60%, 1.0111 62.5%, 1.011 65%, 1.0104 67.5%, 1.0097 70%, 1.0087 72.5%, 1.0077 75%, 1.0067 77.5%, 1.0058 80%, 1.0049 82.5%, 1.004 85%, 1.0033 87.5%, 1.0026 90%, 1.0021 92.5%, 1.0016 95%, 1.0012 97.5%, 1);
}
</style>
