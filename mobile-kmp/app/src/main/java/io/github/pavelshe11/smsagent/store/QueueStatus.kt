package io.github.pavelshe11.smsagent.store

import androidx.annotation.StringRes
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.repository.QueueTransfer

enum class QueueStatus(@param:StringRes val labelRes: Int, val pulse: Boolean = false) {
    SYNCING(R.string.queue_status_syncing, true),
    OFFLINE(R.string.queue_status_offline),
    RETRY(R.string.queue_status_retry),
    WAITING(R.string.queue_status_waiting),
    SMS_PENDING(R.string.queue_status_sms_pending),
    SMS_PAUSED(R.string.queue_status_sms_paused),
    IDLE(R.string.queue_status_idle),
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
