<!-- frontend/src/components/devices/DeviceCard.vue -->
<template>
  <div class="device-card">
    <!-- Header -->
    <div class="device-card__header" :class="{ 'device-card__header--online': isOnline }">
      <span class="device-card__type">Mobile phone</span>
      <span class="device-card__sim-badge">Активных SIM: {{ device.sim_list?.length ?? 0 }}</span>
    </div>

    <!-- Body -->
    <div class="device-card__body">
      <div class="device-card__name-row">
        <span class="device-card__icon">📱</span>
        <div>
          <div class="device-card__name">{{ device.name }}</div>
          <div class="device-card__uuid">{{ device.device_id }}</div>
        </div>
      </div>

      <div class="device-card__info">
        <div class="device-card__info-row">
          <span class="device-card__info-label">Последний отклик</span>
          <span class="device-card__status-badge" :class="isOnline ? 'badge--online' : 'badge--offline'">
            {{ isOnline ? 'Online' : 'Offline' }}
          </span>
        </div>
        <div class="device-card__info-date">{{ lastOnlineFormatted }}</div>
      </div>

      <div class="device-card__battery-row">
        <span>{{ device.is_charging ? 'Заряжается' : 'Не заряжается' }}</span>
        <span class="device-card__battery">🔋 {{ device.battery }}%</span>
      </div>
      <div class="device-card__battery-bar">
        <div class="device-card__battery-fill" :style="{ width: device.battery + '%' }" />
      </div>

      <!-- Settings -->
      <div class="device-card__settings-title">Настройки</div>
      <div class="device-card__settings">
        <!-- SIM selector -->
        <div class="device-card__setting-row">
          <span>SIM</span>
          <select class="device-card__select" :value="device.to_sim" @change="onSimChange">
            <option :value="-2">Дефолтная</option>
            <option :value="-1">Случайная</option>
            <option
              v-for="sim in device.sim_list"
              :key="sim.slot"
              :value="sim.slot"
            >
              {{ sim.operator || `SIM ${sim.slot + 1}` }}
            </option>
          </select>
        </div>

        <!-- SMS toggle -->
        <div class="device-card__setting-row">
          <span>Отправка SMS</span>
          <button
            class="device-card__toggle"
            :class="{ 'device-card__toggle--on': device.is_active }"
            @click="onToggleSms"
          >
            {{ device.is_active ? '✓' : '✗' }}
          </button>
        </div>

        <!-- Delay -->
        <div class="device-card__setting-row">
          <span>Задержка (сек)</span>
          <input
            class="device-card__input"
            type="number"
            min="0"
            :value="device.sms_delay"
            @change="onDelayChange"
          />
        </div>

        <!-- Delete -->
        <div class="device-card__setting-row">
          <span />
          <button class="device-card__delete" @click="onDelete">🗑 Удалить</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup>
import { computed } from 'vue'
import { useDevicesStore } from '../../stores/devices'

const props = defineProps({
  device: {
    type: Object,
    required: true,
  },
})

const store = useDevicesStore()

// Считаем online: последний отклик был менее 2 минут назад
const isOnline = computed(() => {
  if (!props.device.last_online_date) return false
  return Date.now() / 1000 - props.device.last_online_date < 120
})

const lastOnlineFormatted = computed(() => {
  if (!props.device.last_online_date) return '—'
  return new Date(props.device.last_online_date * 1000).toLocaleString('ru-RU')
})

async function onSimChange(e) {
  await store.updateDevice(props.device.device_id, { to_sim: Number(e.target.value) })
}

async function onToggleSms() {
  await store.updateDevice(props.device.device_id, { is_active: !props.device.is_active })
}

async function onDelayChange(e) {
  const val = Math.max(0, Number(e.target.value))
  await store.updateDevice(props.device.device_id, { sms_delay: val })
}

async function onDelete() {
  if (!confirm(`Удалить устройство «${props.device.name}»?`)) return
  await store.removeDevice(props.device.device_id)
}
</script>

<style scoped>
.device-card {
  background: #1e1e3a;
  border-radius: 12px;
  overflow: hidden;
  width: 340px;
}
.device-card__header {
  background: #8b2020;
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 8px 14px;
  font-size: 13px;
  color: rgba(255,255,255,0.9);
}
.device-card__header--online {
  background: #1a7a3a;
}
.device-card__sim-badge {
  font-size: 12px;
  opacity: 0.85;
}
.device-card__body {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.device-card__name-row {
  display: flex;
  align-items: center;
  gap: 12px;
}
.device-card__icon { font-size: 28px; }
.device-card__name {
  font-size: 15px;
  font-weight: 600;
  color: #fff;
}
.device-card__uuid {
  font-size: 11px;
  color: rgba(255,255,255,0.4);
  word-break: break-all;
}
.device-card__info-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
.device-card__info-label { font-size: 13px; color: rgba(255,255,255,0.6); }
.device-card__info-date { font-size: 12px; color: rgba(255,255,255,0.45); }
.badge--online {
  background: #1a7a3a;
  color: #7fffb0;
  padding: 3px 10px;
  border-radius: 20px;
  font-size: 12px;
}
.badge--offline {
  background: rgba(255,255,255,0.1);
  color: rgba(255,255,255,0.55);
  padding: 3px 10px;
  border-radius: 20px;
  font-size: 12px;
}
.device-card__battery-row {
  display: flex;
  justify-content: space-between;
  font-size: 13px;
  color: rgba(255,255,255,0.6);
}
.device-card__battery { color: #fff; }
.device-card__battery-bar {
  height: 6px;
  background: rgba(255,255,255,0.1);
  border-radius: 3px;
  overflow: hidden;
}
.device-card__battery-fill {
  height: 100%;
  background: #2ecc71;
  border-radius: 3px;
}
.device-card__settings-title {
  font-size: 12px;
  color: rgba(255,255,255,0.35);
  text-transform: uppercase;
  letter-spacing: 0.05em;
  text-align: center;
}
.device-card__settings {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
.device-card__setting-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-size: 13px;
  color: rgba(255,255,255,0.7);
}
.device-card__select {
  background: rgba(255,255,255,0.08);
  border: 1px solid rgba(255,255,255,0.12);
  border-radius: 6px;
  color: #fff;
  padding: 4px 8px;
  font-size: 12px;
  cursor: pointer;
}
.device-card__toggle {
  width: 48px;
  height: 24px;
  border-radius: 12px;
  border: none;
  cursor: pointer;
  font-size: 12px;
  transition: background 0.2s;
  background: rgba(255,255,255,0.15);
  color: rgba(255,255,255,0.6);
}
.device-card__toggle--on {
  background: #2ecc71;
  color: #fff;
}
.device-card__input {
  width: 64px;
  background: rgba(255,255,255,0.08);
  border: 1px solid rgba(255,255,255,0.12);
  border-radius: 6px;
  color: #fff;
  padding: 4px 8px;
  font-size: 12px;
  text-align: right;
}
.device-card__delete {
  background: transparent;
  border: none;
  color: #e74c3c;
  cursor: pointer;
  font-size: 13px;
  padding: 4px 8px;
  border-radius: 6px;
  transition: background 0.15s;
}
.device-card__delete:hover { background: rgba(231,76,60,0.12); }
</style>
