<template>
  <div style="background:var(--bg-card);border:1px solid var(--border-sub);border-radius:10px;overflow:hidden;flex-shrink:0">
    <div style="padding:12px 16px;display:flex;align-items:center;gap:8px">
      <AppIcon name="info" :size="14" color="var(--fg-muted)"/>
      <span style="font-size:14px;font-weight:800;color:var(--fg);letter-spacing:-0.01em">{{ uiText.webhooks.howItWorks }}</span>
    </div>
    <div style="padding:0 16px 16px;display:flex;flex-direction:column;gap:16px">
      <div style="font-size:13px;color:var(--fg-muted);line-height:1.6">
        {{ uiText.webhooks.description }}
        <span style="font-family:'JetBrains Mono',monospace;color:var(--fg)">{{ uiText.webhooks.successStatus }}</span>.
      </div>
      <div style="display:flex;flex-direction:column">
        <div v-for="(s, i) in STEPS" :key="i" style="display:flex;gap:12px">
          <div style="display:flex;flex-direction:column;align-items:center;width:22px;flex-shrink:0">
            <div style="width:22px;height:22px;border-radius:6px;background:#FF64001A;color:var(--accent);font-family:'JetBrains Mono',monospace;font-size:11px;font-weight:700;display:flex;align-items:center;justify-content:center">{{ i + 1 }}</div>
            <div v-if="i < STEPS.length - 1" style="flex:1;width:1px;min-height:10px;background:var(--border-str);margin:4px 0"/>
          </div>
          <div :style="{ fontSize: '13px', color: 'var(--fg)', lineHeight: 1.5, paddingTop: '2px', paddingBottom: i < STEPS.length - 1 ? '14px' : 0 }">{{ s }}</div>
        </div>
      </div>
      <div style="display:flex;flex-direction:column;gap:8px">
        <div style="font-size:11px;font-weight:700;color:var(--fg-muted);text-transform:uppercase;letter-spacing:0.06em">{{ uiText.webhooks.availableEvents }}</div>
        <div style="display:flex;flex-wrap:wrap;gap:6px">
          <span v-for="e in WEBHOOK_EVENTS" :key="e.id"
            :style="{ display: 'inline-flex', alignItems: 'center', height: '26px', padding: '0 10px', borderRadius: '6px', background: webhookEventColor(e.group) + '14', color: webhookEventColor(e.group), fontSize: '12px', fontWeight: 600, whiteSpace: 'nowrap' }">
            {{ e.label }}
          </span>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { uiText } from '../../resources/uiText.js'
import AppIcon from '../ui/AppIcon.vue'
import { WEBHOOK_EVENTS } from '../../stores/webhooks'
import { webhookEventColor } from './eventColor'

const STEPS = [
  uiText.webhooks.setupAddress,
  uiText.webhooks.chooseSubscription,
  uiText.webhooks.acceptBatches,
  uiText.webhooks.processBatches,
]

</script>
