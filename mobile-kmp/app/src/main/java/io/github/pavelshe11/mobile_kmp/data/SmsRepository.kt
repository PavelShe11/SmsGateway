package io.github.pavelshe11.mobile_kmp.data

import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.mobile_kmp.di.AppGraph
import kotlinx.coroutines.flow.first

@Inject
@SingleIn(AppGraph::class)
class SmsRepository(
    private val queue: SmsQueue,
    private val apiClient: GatewayApiClient,
    private val storage: AppStorage,
) {
    private val terminalStatuses = setOf("sent", "send_error", "delivered", "delivery_error")

    suspend fun reportSmsStatus(smsId: String, status: String, error: String? = null, simSlot: Int? = null) {
        queue.upsertOutgoing(smsId, status, error)
        val (apiUrl, token) = credentials() ?: return
        apiClient.reportSmsStatus(apiUrl, token, smsId, status, error, simSlot).onSuccess {
            if (status in terminalStatuses) queue.removeOutgoing(smsId)
        }
    }

    suspend fun reportIncomingSms(phoneNumber: String, message: String, simSlot: Int?) {
        val item = PendingIncomingSms(phoneNumber, message, simSlot)
        val (apiUrl, token) = credentials() ?: run {
            queue.addIncoming(item)
            return
        }
        apiClient.receiveSmsAll(apiUrl, token, listOf(item))
            .onFailure { queue.addIncoming(item) }
    }

    suspend fun syncAll() {
        val (apiUrl, token) = credentials() ?: return

        queue.readOutgoing().forEach { item ->
            apiClient.reportSmsStatus(apiUrl, token, item.smsId, item.status, item.error)
                .onSuccess { queue.removeOutgoing(item.smsId) }
        }

        val incoming = queue.readIncoming()
        if (incoming.isEmpty()) return
        apiClient.receiveSmsAll(apiUrl, token, incoming)
            .onSuccess { queue.replaceIncoming(emptyList()) }
    }

    private suspend fun credentials(): Pair<String, String>? {
        val url = storage.serverUrl.first() ?: return null
        val token = storage.deviceToken.first() ?: return null
        return url to token
    }
}
