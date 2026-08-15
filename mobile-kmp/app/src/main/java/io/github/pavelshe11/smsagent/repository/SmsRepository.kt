package io.github.pavelshe11.smsagent.repository

import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.smsagent.data.AccountSettingsStorage
import io.github.pavelshe11.smsagent.data.AppStorage
import io.github.pavelshe11.smsagent.data.DeviceInfo
import io.github.pavelshe11.smsagent.data.GatewayApiClient
import io.github.pavelshe11.smsagent.data.GatewayWsClient
import io.github.pavelshe11.smsagent.data.PendingIncomingSms
import io.github.pavelshe11.smsagent.data.PendingSmsStatus
import io.github.pavelshe11.smsagent.data.SmsQueueStorage
import io.github.pavelshe11.smsagent.data.SmsStatus
import io.github.pavelshe11.smsagent.data.UnauthorizedException
import io.github.pavelshe11.smsagent.di.AppGraph
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.emptyFlow

@Inject
@SingleIn(AppGraph::class)
class SmsRepository(
    private val queueStorage: SmsQueueStorage,
    private val settingsStorage: AccountSettingsStorage,
    private val apiClient: GatewayApiClient,
    private val appStorage: AppStorage,
) {
    private val terminalStatuses = setOf(SmsStatus.SEND_ERROR, SmsStatus.DELIVERED, SmsStatus.DELIVERY_ERROR)

    // WHY: не эмитим пустоту — см. AccountRepository.activeSettings.
    val activeOutgoing: Flow<List<PendingSmsStatus>> = appStorage.activeUserId.flatMapLatest { id ->
        if (id == null) emptyFlow() else queueStorage.forAccount(id).outgoing
    }

    suspend fun isQueueEmpty(userId: String): Boolean = queueStorage.forAccount(userId).isEmpty()

    suspend fun clearIncoming(userId: String) {
        queueStorage.forAccount(userId).replaceIncoming(emptyList())
    }

    /** @return true — задача новая и её нужно физически отправить; false — дубль, статус просто досылается заново. */
    suspend fun enqueue(userId: String, smsId: String, phone: String, text: String): Boolean {
        val queue = queueStorage.forAccount(userId)
        val isNew = queue.add(smsId, phone, text)
        val account = settingsStorage.forAccount(userId).data.first()
        apiClient.updateSmsStatus(smsId, SmsStatus.PROCESSING, token = account.deviceToken, baseUrl = account.serverUrl)
        return isNew
    }

    suspend fun updateStatus(userId: String, smsId: String, status: SmsStatus, error: String? = null, simSlot: Int? = null) {
        val queue = queueStorage.forAccount(userId)
        val current = queue.outgoing.first().find { it.smsId == smsId } ?: return
        if (status.rank <= current.status.rank) return

        queue.updateStatus(smsId, status, error)
        val account = settingsStorage.forAccount(userId).data.first()
        apiClient.updateSmsStatus(smsId, status, error, simSlot, token = account.deviceToken, baseUrl = account.serverUrl)
            .onSuccess { if (status in terminalStatuses) queue.removeOutgoing(smsId) }
    }

    suspend fun saveIncomingSms(userId: String, correspondentPhoneNumber: String, message: String, simInfo: DeviceInfo.SimInfo?) {
        val account = settingsStorage.forAccount(userId).data.first()
        val item = PendingIncomingSms(correspondentPhoneNumber, message, simInfo?.toWire())
        apiClient.sendSmsAll(listOf(item), token = account.deviceToken, baseUrl = account.serverUrl)
            .onFailure { queueStorage.forAccount(userId).addIncoming(item) }
    }

    private fun DeviceInfo.SimInfo.toWire() = GatewayWsClient.SimInfo(slot, operator, carrierId, phoneNumber)

    /** @return failure с [UnauthorizedException], если сервер отверг устройство — досылать больше некуда. */
    suspend fun syncOutgoing(userId: String): Result<Unit> {
        val accountSettings = settingsStorage.forAccount(userId).data.first()
        val queue = queueStorage.forAccount(userId)
        queue.outgoing.first().forEach { item ->
            val result = apiClient.updateSmsStatus(
                item.smsId,
                item.status,
                item.error,
                token = accountSettings.deviceToken,
                baseUrl = accountSettings.serverUrl
            ).onSuccess { if (item.status in terminalStatuses) queue.removeOutgoing(item.smsId) }
            if (result.exceptionOrNull() is UnauthorizedException) return result
        }
        return Result.success(Unit)
    }

    suspend fun syncAll(userId: String) {
        syncOutgoing(userId)
        val queue = queueStorage.forAccount(userId)
        val incoming = queue.incoming.first()
        if (incoming.isEmpty()) return
        val accountSettings = settingsStorage.forAccount(userId).data.first()
        apiClient.sendSmsAll(
            incoming,
            token = accountSettings.deviceToken,
            baseUrl = accountSettings.serverUrl
        ).onSuccess { queue.replaceIncoming(emptyList()) }
    }
}
