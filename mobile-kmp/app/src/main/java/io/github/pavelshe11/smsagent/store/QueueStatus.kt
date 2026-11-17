package io.github.pavelshe11.smsagent.store

import io.github.pavelshe11.smsagent.repository.QueueTransfer

enum class QueueStatus(val label: String, val pulse: Boolean = false) {
    SYNCING("Синхронизация с сервером", true),
    OFFLINE("Ожидание подключения к серверу"),
    RETRY("Не удалось синхронизировать — ожидание повтора"),
    WAITING("Ожидание синхронизации с сервером"),
    SMS_PENDING("SMS ожидают отправки телефоном"),
    SMS_PAUSED("Отправка SMS отключена"),
    IDLE("Нет данных для синхронизации"),
}

internal fun queueStatus(state: GatewayState, transfer: QueueTransfer): QueueStatus {
    val pending = state.outgoingQueue.any { !it.synced } || state.incomingQueue.isNotEmpty()
    return when {
        transfer.requesting -> QueueStatus.SYNCING
        pending && !state.isConnected -> QueueStatus.OFFLINE
        pending && transfer.retryPending -> QueueStatus.RETRY
        pending -> QueueStatus.WAITING
        state.queueCount > 0 && !state.isSendingEnabled -> QueueStatus.SMS_PAUSED
        state.queueCount > 0 -> QueueStatus.SMS_PENDING
        else -> QueueStatus.IDLE
    }
}
