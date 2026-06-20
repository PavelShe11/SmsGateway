<template>
  <div style="position:relative;display:inline-flex" ref="container">
    <button @click="toggleOpen" :style="btnStyle" @mouseenter="hovered = true" @mouseleave="hovered = false">
      <AppIcon name="clock" :size="13" :color="enabled ? '#FF6400' : '#666666'"/>
      <span v-if="enabled" :style="{ fontFamily: '\'JetBrains Mono\', monospace', fontSize: '12px', fontWeight: 600, color: '#FF6400' }">
        {{ selectedOpt.label }} · {{ countdown }}s
      </span>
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
          <span style="width:16px;display:inline-flex;align-items:center;flex-shrink:0">
            <AppIcon
              v-if="(opt.value === null ? !enabled : (enabled && selectedValue === opt.value))"
              name="check"
              :size="13"
              color="#FF6400"
            />
          </span>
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
  background:      '#202020',
  border:          '1px solid #2E2E2E',
  borderRadius:    '10px',
  padding:         '4px 0',
  zIndex:          9999,
  minWidth:        '150px',
  boxShadow:       '0 8px 28px rgba(0,0,0,0.5)',
  display:         'flex',
  flexDirection:   'column',
}))

function optStyle(value) {
  const isOff      = value === null
  const key        = isOff ? 'off' : value
  const isHovered  = dropHovered.value === key
  const isSelected = isOff ? !enabled.value : (enabled.value && selectedValue.value === value)
  return {
    width:        '100%',
    height:       '34px',
    padding:      '0 14px',
    display:      'flex',
    alignItems:   'center',
    gap:          '10px',
    cursor:       'pointer',
    fontFamily:   "'Manrope', system-ui, sans-serif",
    fontSize:     '13px',
    color:        isSelected ? '#FF6400' : '#FFFFFF',
    background:   isHovered ? '#242424' : 'transparent',
    fontWeight:   isSelected ? 700 : 400,
  }
}

const btnStyle = computed(() => ({
  height:       '30px',
  padding:      enabled.value ? '0 10px' : '0 8px',
  borderRadius: '8px',
  background:   open.value ? '#242424' : 'transparent',
  border:       `1px solid ${enabled.value ? 'rgba(255,100,0,0.33)' : '#2E2E2E'}`,
  color:        enabled.value ? '#FF6400' : '#666666',
  fontFamily:   'inherit',
  cursor:       'pointer',
  display:      'inline-flex',
  alignItems:   'center',
  justifyContent: 'center',
  gap:          '6px',
  whiteSpace:   'nowrap',
  flexShrink:   0,
  transition:   'all 80ms',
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
