<template>
  <div style="position:relative" ref="container">
    <button @click="toggleOpen" :style="btnStyle" @mouseenter="hovered = true" @mouseleave="hovered = false">
      <AppIcon name="clock" :size="13" :color="enabled ? '#38BDF8' : '#8A9199'"/>
      <template v-if="enabled">
        <span :style="{ fontFamily: 'inherit', fontSize: '13px', fontWeight: 500, color: '#38BDF8' }">
          {{ selectedOpt.label }} · {{ countdown }}s
        </span>
        <AppIcon name="chevronDown" :size="11" color="#8A9199"/>
      </template>
    </button>

    <Teleport to="body">
      <div v-if="open" :style="dropdownStyle">
        <div
          v-for="opt in OPTIONS"
          :key="opt.value ?? 'off'"
          @click="select(opt.value)"
          @mouseenter="dropHovered = opt.value ?? 'off'"
          @mouseleave="dropHovered = null"
          :style="optStyle(opt.value)"
        >
          <AppIcon
            v-if="(opt.value === null ? !enabled : (enabled && selectedValue === opt.value))"
            name="check"
            :size="12"
            color="#38BDF8"
          />
          <span v-else style="width:12px;display:inline-block"/>
          <span>{{ opt.label }}</span>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onBeforeUnmount, watch } from 'vue'
import AppIcon from './AppIcon.vue'

const props = defineProps({
  storageKey: { type: String, required: true },
})

const emit = defineEmits(['refresh'])

const OPTIONS = [
  { label: 'Off',    value: null },
  { label: '1 sec',  value: 1 },
  { label: '5 sec',  value: 5 },
  { label: '10 sec', value: 10 },
  { label: '30 sec', value: 30 },
  { label: '1 min',  value: 60 },
  { label: '5 min',  value: 300 },
]

const container  = ref(null)
const open       = ref(false)
const hovered    = ref(false)
const dropHovered = ref(null)
const enabled    = ref(false)
const selectedValue = ref(30)
const countdown  = ref(0)
let   timer      = null
let   dropdownEl = null

const STORAGE_KEY = computed(() => `auto-refresh:${props.storageKey}`)

const selectedOpt = computed(() =>
  OPTIONS.find(o => o.value === selectedValue.value) || OPTIONS[3]
)

// ── persistence ──────────────────────────────────────────────────────────
function save() {
  try {
    localStorage.setItem(STORAGE_KEY.value, JSON.stringify({
      enabled:  enabled.value,
      interval: selectedValue.value,
    }))
  } catch {}
}

function load() {
  try {
    const raw = localStorage.getItem(STORAGE_KEY.value)
    if (!raw) return
    const parsed = JSON.parse(raw)
    selectedValue.value = parsed.interval ?? 30
    if (parsed.enabled) startTimer()
  } catch {}
}

// ── timer ─────────────────────────────────────────────────────────────────
function startTimer() {
  stopTimer()
  enabled.value  = true
  countdown.value = selectedValue.value
  timer = setInterval(() => {
    countdown.value--
    if (countdown.value <= 0) {
      emit('refresh')
      countdown.value = selectedValue.value
    }
  }, 1000)
}

function stopTimer() {
  if (timer) { clearInterval(timer); timer = null }
  enabled.value = false
}

// ── dropdown ──────────────────────────────────────────────────────────────
function toggleOpen() {
  open.value = !open.value
}

function select(value) {
  open.value = false
  if (value === null) {
    stopTimer()
  } else {
    selectedValue.value = value
    startTimer()
  }
  save()
}

// click-outside to close dropdown
function onDocClick(e) {
  if (!open.value) return
  const el = container.value
  if (el && !el.contains(e.target) && dropdownEl && !dropdownEl.contains(e.target)) {
    open.value = false
  }
}

// ── positioning ──────────────────────────────────────────────────────────
const dropdownPos = ref({ top: 0, right: 0 })

watch(open, (val) => {
  if (val) {
    requestAnimationFrame(() => {
      const rect = container.value?.getBoundingClientRect()
      if (rect) {
        dropdownPos.value = {
          top:   rect.bottom + window.scrollY + 4,
          right: window.innerWidth - rect.right,
        }
      }
    })
  }
})

const dropdownStyle = computed(() => ({
  position:        'fixed',
  top:             `${container.value?.getBoundingClientRect().bottom + 4}px`,
  right:           `${window.innerWidth - (container.value?.getBoundingClientRect().right ?? 0)}px`,
  background:      '#1E293B',
  border:          '1px solid #3C4250',
  borderRadius:    '6px',
  padding:         '4px',
  zIndex:          9999,
  minWidth:        '130px',
  boxShadow:       '0 8px 24px rgba(0,0,0,0.4)',
  display:         'flex',
  flexDirection:   'column',
  gap:             '1px',
}))

function optStyle(value) {
  const isOff      = value === null
  const key        = isOff ? 'off' : value
  const isHovered  = dropHovered.value === key
  const isSelected = isOff ? !enabled.value : (enabled.value && selectedValue.value === value)
  return {
    display:      'flex',
    alignItems:   'center',
    gap:          '8px',
    padding:      '5px 10px',
    borderRadius: '4px',
    cursor:       'pointer',
    fontSize:     '13px',
    color:        isSelected ? '#38BDF8' : '#DCDCDC',
    background:   isHovered ? '#2A2F36' : 'transparent',
    fontWeight:   isSelected ? 600 : 400,
    marginTop:    isOff ? 0 : (value === 1 ? '3px' : 0),
    borderTop:    (value === 1) ? '1px solid #2B313A' : 'none',
    paddingTop:   (value === 1) ? '8px' : '5px',
  }
}

const btnStyle = computed(() => ({
  height:       '28px',
  width:        enabled.value ? undefined : '28px',
  padding:      enabled.value ? '0 10px' : '0',
  borderRadius: '4px',
  background:   hovered.value ? '#2A2F36' : 'transparent',
  border:       `1px solid ${enabled.value ? 'rgba(56,189,248,0.4)' : '#3C4250'}`,
  color:        '#DCDCDC',
  fontFamily:   'inherit',
  cursor:       'pointer',
  display:      'inline-flex',
  alignItems:   'center',
  justifyContent: 'center',
  gap:          '6px',
  whiteSpace:   'nowrap',
  flexShrink:   0,
  transition:   'background 80ms, border-color 80ms',
}))

onMounted(() => {
  load()
  document.addEventListener('click', onDocClick, { capture: true })
})

onBeforeUnmount(() => {
  stopTimer()
  document.removeEventListener('click', onDocClick, { capture: true })
})
</script>
