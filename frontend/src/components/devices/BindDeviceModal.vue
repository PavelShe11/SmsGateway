<template>
  <JbModal :open="true" title="// connect device" width="fit-content" @close="$emit('close')">
    <div style="padding:18px">
      <div style="font-size:13px;color:#8A9199;line-height:1.5;margin-bottom:16px">
        Open the SMS Gateway Agent app on the phone you want to connect. Enter the code below.
      </div>

      <!-- Code display -->
      <div :style="codeBlockStyle">
        <div v-if="loading" style="color:#5C6370;font-size:13px;padding:24px 0;font-family:'JetBrains Mono',monospace">// generating code...</div>
        <template v-else>
          <div style="display:flex;gap:8px">
            <div v-for="(d, i) in codeDigits" :key="i" :style="digitStyle">{{ d }}</div>
          </div>
          <div v-if="expired" style="font-size:12px;color:#FF6B68;font-weight:600;display:inline-flex;align-items:center;gap:5px">
            <AppIcon name="alertTriangle" :size="12" color="currentColor"/> Code expired
          </div>
          <div v-else :style="{
            fontSize:'12px',color: lowTime ? '#CC7832' : '#8A9199',
            fontFamily:'\'JetBrains Mono\',monospace',
            display:'inline-flex',alignItems:'center',gap:'5px'
          }">
            <AppIcon name="clock" :size="12" color="currentColor"/> expires in {{ timeLeft }}
          </div>
        </template>
      </div>

      <!-- Status -->
      <div style="margin-top:14px;padding:10px;background:#1B1F24;border-radius:4px;border:1px dashed #2B313A;font-family:'JetBrains Mono',monospace;font-size:12px;color:#8A9199">
        {{ expired ? '// generate a new code to continue' : '// waiting for device to connect...' }}
      </div>
    </div>

    <div style="padding:10px 14px;border-top:1px solid #2B313A;display:flex;gap:8px;justify-content:flex-end">
      <BaseButton variant="secondary" @click="$emit('close')">Close</BaseButton>
      <BaseButton :variant="expired ? 'primary' : 'secondary'" icon="rotateCcw" @click="generate" :disabled="loading">
        {{ expired ? 'Generate new code' : 'Regenerate' }}
      </BaseButton>
    </div>
  </JbModal>
</template>

<script setup>
import { ref, onMounted, onUnmounted, computed } from 'vue'
import { generateBindingCode } from '../../api/devices'
import AppIcon from '../ui/AppIcon.vue'
import BaseButton from '../ui/BaseButton.vue'
import JbModal from '../ui/JbModal.vue'
import { emitToast } from '../../composables/useToast'

defineEmits(['close'])

const code = ref('')
const expiresAt = ref(0)
const loading = ref(false)
const tick = ref(0)
let timer = null

const codeDigits = computed(() => code.value ? code.value.split('') : [])

const secondsLeft = computed(() => {
  void tick.value
  return Math.max(0, Math.round(expiresAt.value - Date.now() / 1000))
})

const expired = computed(() => !loading.value && code.value && secondsLeft.value === 0)
const lowTime = computed(() => secondsLeft.value <= 30 && !expired.value)

const timeLeft = computed(() => {
  const m = Math.floor(secondsLeft.value / 60)
  const s = secondsLeft.value % 60
  return `${String(m).padStart(2, '0')}:${String(s).padStart(2, '0')}`
})

const codeBlockStyle = computed(() => ({
  padding: '24px',
  background: '#1B1F24',
  border: `1px solid ${expired.value ? '#FF6B68' : '#3C4250'}`,
  borderRadius: '6px',
  display: 'flex',
  flexDirection: 'column',
  alignItems: 'center',
  gap: '14px',
  opacity: expired.value ? 0.6 : 1,
  transition: 'opacity 200ms',
}))

const digitStyle = computed(() => ({
  width: '44px',
  height: '56px',
  borderRadius: '4px',
  background: '#1E293B',
  border: '1px solid #3C4250',
  display: 'flex',
  alignItems: 'center',
  justifyContent: 'center',
  fontFamily: "'JetBrains Mono', monospace",
  fontSize: '28px',
  fontWeight: 500,
  color: expired.value ? '#5C6370' : '#38BDF8',
  letterSpacing: '-0.02em',
}))

async function generate() {
  loading.value = true
  try {
    const res = await generateBindingCode()
    code.value = res.code
    expiresAt.value = res.expires_at
  } catch {
    emitToast({ text: 'Failed to generate code', kind: 'error' })
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  generate()
  timer = setInterval(() => { tick.value++ }, 1000)
})

onUnmounted(() => clearInterval(timer))
</script>
