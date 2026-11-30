<template>
  <div :style="wrapStyle" ref="container">
    <button type="button" :disabled="disabled" :style="btnStyle" @click="toggleOpen">
      <span :style="labelStyle">{{ currentLabel }}</span>
      <AppIcon name="chevronDown" :size="12" color="var(--fg-muted)" :style="{ marginLeft: '6px', flexShrink: 0, transition: 'transform 120ms', transform: open ? 'rotate(180deg)' : 'none' }"/>
    </button>

    <Teleport to="body">
      <div v-if="open" :style="dropdownStyle" ref="dropdownEl">
        <div
          v-for="opt in normalizedOptions"
          :key="opt.value"
          @click="select(opt.value)"
          @mouseenter="hovered = opt.value"
          @mouseleave="hovered = null"
          :style="optStyle(opt.value)"
        >
          <span style="width:16px;display:inline-flex;align-items:center;flex-shrink:0">
            <AppIcon
              v-if="String(modelValue) === String(opt.value)"
              name="check"
              :size="13"
              color="var(--accent)"
            />
          </span>
          <span style="flex:1;text-align:left;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">{{ opt.label }}</span>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onBeforeUnmount, watch, nextTick } from 'vue'
import AppIcon from './AppIcon.vue'

const props = defineProps({
  modelValue:  { type: [String, Number], default: '' },
  options:     { type: Array, default: () => [] },
  placeholder: { type: String, default: null },
  full:        { type: Boolean, default: false },
  width:       { type: String, default: 'auto' },
  disabled:    { type: Boolean, default: false },
})

const emit = defineEmits(['update:modelValue'])

const container  = ref(null)
const dropdownEl = ref(null)
const open       = ref(false)
const hovered    = ref(null)
const dropdownPos = ref({ top: 0, left: 0, width: 0, dropUp: false })

const normalizedOptions = computed(() =>
  props.options.map(o => (
    o && typeof o === 'object'
      ? { value: o.value, label: o.label ?? String(o.value) }
      : { value: o, label: String(o) }
  ))
)

const currentOpt = computed(() =>
  normalizedOptions.value.find(o => String(o.value) === String(props.modelValue))
)

const currentLabel = computed(() => currentOpt.value?.label ?? props.placeholder ?? '')

const wrapStyle = computed(() => ({
  position:     'relative',
  height:       '30px',
  display:      'inline-flex',
  alignItems:   'center',
  width:        props.full ? '100%' : props.width,
  boxSizing:    'border-box',
}))

const btnStyle = computed(() => ({
  width:           '100%',
  height:          '100%',
  padding:         '0 8px',
  borderRadius:    '6px',
  background:      'var(--bg-input)',
  border:          `1px solid ${open.value ? 'var(--accent)' : 'var(--border-str)'}`,
  color:           'var(--fg)',
  fontFamily:      'inherit',
  fontSize:        '13px',
  fontWeight:      500,
  cursor:          props.disabled ? 'not-allowed' : 'pointer',
  opacity:         props.disabled ? 0.5 : 1,
  display:         'inline-flex',
  alignItems:      'center',
  justifyContent:  'space-between',
  whiteSpace:      'nowrap',
  transition:      'border-color 80ms',
  outline:         'none',
}))

const labelStyle = {
  flex:         1,
  textAlign:    'left',
  overflow:     'hidden',
  textOverflow: 'ellipsis',
  whiteSpace:   'nowrap',
}

const dropdownStyle = computed(() => ({
  position:      'fixed',
  top:           `${dropdownPos.value.top}px`,
  left:          `${dropdownPos.value.left}px`,
  minWidth:      `${dropdownPos.value.width}px`,
  background:    'var(--bg-card)',
  border:        '1px solid var(--border-str)',
  borderRadius:  '4px',
  padding:       '4px 0',
  zIndex:        9999,
  boxShadow:     '0 8px 28px rgba(0,0,0,0.5)',
  maxHeight:     '320px',
  overflowY:     'auto',
  display:       'flex',
  flexDirection: 'column',
}))

function optStyle(value) {
  const isSelected = String(props.modelValue) === String(value)
  const isHovered  = hovered.value === value
  return {
    width:        '100%',
    minHeight:    '34px',
    padding:      '0 14px',
    display:      'flex',
    alignItems:   'center',
    gap:          '10px',
    cursor:       'pointer',
    fontFamily:   "'Manrope', system-ui, sans-serif",
    fontSize:     '13px',
    color:        isSelected ? 'var(--accent)' : 'var(--fg)',
    background:   isHovered ? 'var(--row-hover)' : 'transparent',
    fontWeight:   isSelected ? 700 : 400,
  }
}

function recomputePos() {
  const rect = container.value?.getBoundingClientRect()
  if (!rect) return
  const spaceBelow = window.innerHeight - rect.bottom
  const dropUp = spaceBelow < 200 && rect.top > spaceBelow
  dropdownPos.value = {
    top:   dropUp ? Math.max(8, rect.top - 4 - 320) : rect.bottom + 4,
    left:  rect.left,
    width: rect.width,
    dropUp,
  }
}

function toggleOpen() {
  if (props.disabled) return
  open.value = !open.value
}

function select(value) {
  emit('update:modelValue', String(value))
  open.value = false
}

function onDocClick(e) {
  if (!open.value) return
  const c = container.value
  const d = dropdownEl.value
  if (c && !c.contains(e.target) && (!d || !d.contains(e.target))) {
    open.value = false
  }
}

function onKey(e) {
  if (open.value && e.key === 'Escape') open.value = false
}

watch(open, async (val) => {
  if (val) {
    await nextTick()
    recomputePos()
  }
})

onMounted(() => {
  document.addEventListener('click', onDocClick, { capture: true })
  document.addEventListener('keydown', onKey)
  window.addEventListener('resize', recomputePos)
  window.addEventListener('scroll', recomputePos, true)
})

onBeforeUnmount(() => {
  document.removeEventListener('click', onDocClick, { capture: true })
  document.removeEventListener('keydown', onKey)
  window.removeEventListener('resize', recomputePos)
  window.removeEventListener('scroll', recomputePos, true)
})
</script>
