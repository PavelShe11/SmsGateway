package io.github.pavelshe11.smsagent.repository

import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.smsagent.data.AccountSettings
import io.github.pavelshe11.smsagent.data.AccountSettingsStorage
import io.github.pavelshe11.smsagent.data.AppStorage
import io.github.pavelshe11.smsagent.data.GatewayApiClient
import io.github.pavelshe11.smsagent.data.SmsQueueStorage
import io.github.pavelshe11.smsagent.di.AppGraph
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.emptyFlow

@Inject
@SingleIn(AppGraph::class)
class AccountRepository(
    private val settingsStorage: AccountSettingsStorage,
    private val apiClient: GatewayApiClient,
    private val queueStorage: SmsQueueStorage,
    private val appStorage: AppStorage,
) {
    // WHY: не эмитим пустоту. Отвязка меняет activeUserId раньше, чем навигация успевает увести
    // на экран привязки, — на разнице пользователь видел выпотрошенные Home и Settings.
    val activeSettings: Flow<AccountSettings?> = appStorage.activeUserId.flatMapLatest { id ->
        if (id == null) emptyFlow() else settingsStorage.forAccount(id).data
    }

    val accountIds: Set<String> get() = queueStorage.accountIds

    suspend fun activeSettingsOrNull(): AccountSettings? {
        val id = appStorage.activeUserId.first() ?: return null
        return settingsStorage.forAccount(id).data.first()
    }

    suspend fun settingsForAccount(userId: String): AccountSettings =
        settingsStorage.forAccount(userId).data.first()

    suspend fun updateForAccount(userId: String, transform: (AccountSettings) -> AccountSettings) {
        settingsStorage.forAccount(userId).updateData(transform)
    }

    suspend fun updateActive(transform: (AccountSettings) -> AccountSettings) {
        val id = appStorage.activeUserId.first() ?: return
        updateForAccount(id, transform)
    }

    suspend fun bind(connectUrl: String, deviceName: String, androidId: String): Result<String> {
        val body = apiClient.bindDevice(connectUrl, deviceName, androidId).getOrElse { return Result.failure(it) }
        settingsStorage.forAccount(body.userId).updateData {
            it.copy(
                deviceToken = body.deviceToken,
                deviceId = body.deviceId,
                shortDeviceId = body.shortDeviceId,
                deviceName = deviceName,
                serverUrl = body.apiUrl,
            )
        }
        return Result.success(body.userId)
    }

    suspend fun unbind(userId: String): Result<Unit> {
        val account = settingsStorage.forAccount(userId).data.first()
        return apiClient.unbindDevice(account.deviceId, account.deviceToken, account.serverUrl)
    }

    suspend fun forget(userId: String) {
        settingsStorage.forget(userId)
        queueStorage.forget(userId)
    }
}
