<!-- frontend/src/views/DevicesView.vue -->
<template>
  <div class="devices-page">
    <div class="devices-page__header">
      <h1 class="devices-page__title">Список подключённых устройств:</h1>
      <button class="devices-page__refresh" @click="store.fetchDevices()" title="Обновить">⟳</button>
    </div>

    <!-- Состояние загрузки -->
    <div v-if="store.loading" class="devices-page__state">Загрузка...</div>
    <div v-else-if="store.error" class="devices-page__state devices-page__state--error">{{ store.error }}</div>

    <!-- Список карточек -->
    <div v-else class="devices-page__grid">
      <DeviceCard
        v-for="device in store.devices"
        :key="device.device_id"
        :device="device"
      />
      <div v-if="store.devices.length === 0" class="devices-page__empty">
        Нет подключённых устройств
      </div>
    </div>

    <!-- Примечание -->
    <p class="devices-page__note">
      <strong>Примечание:</strong> Данные об устройствах обновляются в реальном времени. После ввода кода в приложение подождите пару секунд — устройство появится в списке.
    </p>

    <!-- Правая панель с кнопкой подключения -->
    <div class="devices-page__connect-panel">
      <div class="devices-page__connect-title">Подключение устройства</div>
      <button class="devices-page__connect-btn" @click="showModal = true">
        📱 Показать код
      </button>
      <p class="devices-page__connect-hint">
        Введите код в приложение GoSMS для подключения вашего смартфона.
      </p>
    </div>

    <!-- Модальное окно -->
    <BindDeviceModal v-if="showModal" @close="onModalClose" />
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useDevicesStore } from '../stores/devices'
import DeviceCard from '../components/devices/DeviceCard.vue'
import BindDeviceModal from '../components/devices/BindDeviceModal.vue'

const store = useDevicesStore()
const showModal = ref(false)

onMounted(() => store.fetchDevices())

function onModalClose() {
  showModal.value = false
  // Перезапросить список — вдруг устройство уже подключилось
  store.fetchDevices()
}
</script>

<style scoped>
.devices-page {
  padding: 32px;
  color: #fff;
  position: relative;
  min-height: 100%;
  box-sizing: border-box;
}
.devices-page__header {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 24px;
}
.devices-page__title {
  font-size: 20px;
  font-weight: 600;
  margin: 0;
}
.devices-page__refresh {
  background: rgba(255,255,255,0.08);
  border: 1px solid rgba(255,255,255,0.15);
  border-radius: 8px;
  color: #fff;
  width: 36px;
  height: 36px;
  font-size: 18px;
  cursor: pointer;
  transition: background 0.15s;
}
.devices-page__refresh:hover { background: rgba(255,255,255,0.15); }
.devices-page__grid {
  display: flex;
  flex-wrap: wrap;
  gap: 20px;
}
.devices-page__state {
  color: rgba(255,255,255,0.5);
  font-size: 14px;
  padding: 20px 0;
}
.devices-page__state--error { color: #e74c3c; }
.devices-page__empty {
  color: rgba(255,255,255,0.4);
  font-size: 14px;
  padding: 20px 0;
}
.devices-page__note {
  margin-top: 24px;
  font-size: 13px;
  color: rgba(255,255,255,0.5);
  max-width: 680px;
  line-height: 1.6;
}
.devices-page__note strong { color: rgba(255,255,255,0.75); }
.devices-page__connect-panel {
  position: fixed;
  top: 32px;
  right: 32px;
  background: #1e1e3a;
  border-radius: 12px;
  padding: 24px;
  width: 220px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.devices-page__connect-title {
  font-size: 15px;
  font-weight: 600;
  color: #fff;
}
.devices-page__connect-btn {
  background: #3a6fff;
  border: none;
  border-radius: 8px;
  color: #fff;
  padding: 10px 16px;
  font-size: 14px;
  cursor: pointer;
  transition: opacity 0.15s;
}
.devices-page__connect-btn:hover { opacity: 0.85; }
.devices-page__connect-hint {
  font-size: 12px;
  color: rgba(255,255,255,0.45);
  line-height: 1.5;
  margin: 0;
}
</style>
