package io.github.pavelshe11.mobile_kmp.data

import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.mobile_kmp.di.AppGraph

@Inject
@SingleIn(AppGraph::class)
class SmsRepository(
    private val queue: SmsQueue,
    private val apiClient: GatewayApiClient,
    private val systemInboxWriter: SystemInboxWriter,
) {
    private val terminalStatuses = setOf(SmsStatus.SENT, SmsStatus.SEND_ERROR, SmsStatus.DELIVERED, SmsStatus.DELIVERY_ERROR)

    val activity = queue.activity

    suspend fun updateSmsStatus(
        smsId: String,
        status: SmsStatus,
        error: String? = null,
        simSlot: Int? = null,
        phone: String? = null,
        text: String? = null,
    ) {
        val current = queue.activity.value.find { it.id == smsId }
        if (current != null && status.rank <= current.status.rank) return

        queue.upsertOutgoing(smsId, status, error)
        if (phone != null && text != null) {
            queue.upsertActivity(SmsActivityItem(id = smsId, phone = phone, text = text, status = status, error = error))
        }
        apiClient.updateSmsStatus(smsId, status, error, simSlot).onSuccess {
            if (status in terminalStatuses) queue.removeOutgoing(smsId)
        }
    }

    suspend fun saveIncomingSms(phoneNumber: String, message: String, simSlot: Int?) {
        systemInboxWriter.writeIfDefault(phoneNumber, message, simSlot)
        val item = PendingIncomingSms(phoneNumber, message, simSlot)
        apiClient.sendSmsAll(listOf(item))
            .onFailure { queue.addIncoming(item) }
    }

    suspend fun syncAll() {
        queue.readOutgoing().forEach { item ->
            apiClient.updateSmsStatus(item.smsId, item.status, item.error)
                .onSuccess { queue.removeOutgoing(item.smsId) }
        }

        val incoming = queue.readIncoming()
        if (incoming.isEmpty()) return
        apiClient.sendSmsAll(incoming)
            .onSuccess { queue.replaceIncoming(emptyList()) }
    }
}
