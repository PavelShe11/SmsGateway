<template>
  <div class="az-resize-handle" :class="{ 'is-dragging': dragging, 'is-highlighted': highlighted }"
    role="separator" tabindex="0" aria-orientation="vertical" :aria-label="label"
    :aria-valuenow="Math.round(modelValue)" :aria-valuemin="min" :aria-valuemax="max"
    @pointerdown="start" @pointermove="move" @pointerup="stop" @pointercancel="stop"
    @pointerenter="scheduleHighlight" @pointerleave="hideHighlight"
    @lostpointercapture="dragging = false; hideHighlight()" @keydown="onKey"/>
</template>

<script setup>
import { ref, onBeforeUnmount } from 'vue'

const props = defineProps({
  modelValue: { type: Number, required: true },
  min: { type: Number, required: true },
  max: { type: Number, required: true },
  label: { type: String, required: true },
  percent: Boolean,
})
const emit = defineEmits(['update:modelValue'])
const dragging = ref(false)
const highlighted = ref(false)
let highlightTimer
function hideHighlight() {
  clearTimeout(highlightTimer)
  highlighted.value = false
}
function scheduleHighlight() {
  hideHighlight()
  highlightTimer = setTimeout(() => { highlighted.value = true }, 500)
}
onBeforeUnmount(hideHighlight)
let pointerId, startX, startValue, unitsPerPixel

function update(value) {
  emit('update:modelValue', Math.min(props.max, Math.max(props.min, value)))
}
function start(e) {
  if (e.button !== 0 || dragging.value) return
  const parent = e.currentTarget.parentElement
  const scale = parent.getBoundingClientRect().width / parent.offsetWidth
  if (!scale) return
  unitsPerPixel = props.percent ? 100 / ((parent.clientWidth - e.currentTarget.offsetWidth) * scale) : 1 / scale
  startX = e.clientX
  startValue = props.modelValue
  pointerId = e.pointerId
  e.currentTarget.setPointerCapture(pointerId)
  dragging.value = true
  e.preventDefault()
}
function move(e) {
  if (dragging.value && e.pointerId === pointerId) update(startValue + (e.clientX - startX) * unitsPerPixel)
}
function stop(e) {
  if (!dragging.value || e.pointerId !== pointerId) return
  dragging.value = false
  hideHighlight()
  e.currentTarget.releasePointerCapture(pointerId)
}
function onKey(e) {
  const step = props.percent ? 2 : 10
  const value = { ArrowLeft: props.modelValue - step, ArrowRight: props.modelValue + step, Home: props.min, End: props.max }[e.key]
  if (value == null) return
  e.preventDefault()
  e.stopPropagation()
  update(value)
}
</script>

<style>
.az-resize-handle { position: relative; width: 16px; flex-shrink: 0; cursor: col-resize; touch-action: none; outline: none; z-index: 2; }
.az-resize-handle::after { content: ''; position: absolute; inset: 8px 0; width: 4px; margin: 0 auto; border-radius: 4px; background: color-mix(in srgb, var(--accent) 55%, var(--bg-base)); opacity: 0; }
.az-resize-handle.is-highlighted::after, .az-resize-handle.is-dragging::after { opacity: 1; }
.az-resize-handle:focus-visible { outline: 1px solid var(--accent); outline-offset: -2px; }
body:has(.az-resize-handle.is-dragging), body:has(.az-resize-handle.is-dragging) * { cursor: col-resize !important; user-select: none !important; }
</style>
