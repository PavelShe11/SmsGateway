package io.github.pavelshe11.smsagent.repository

import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.smsagent.data.AccountSettings
import io.github.pavelshe11.smsagent.data.AccountSettingsStorage
import io.github.pavelshe11.smsagent.data.AppStorage
import io.github.pavelshe11.smsagent.data.GatewayApiClient
import io.github.pavelshe11.smsagent.data.SmsQueueStorage
import io.github.pavelshe11.smsagent.di.AppGraph
import java.util.concurrent.ConcurrentHashMap
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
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
    private val sessionLocks = ConcurrentHashMap<String, Mutex>()

    internal suspend fun <T> withAccountSession(userId: String, action: suspend () -> T): T =
        sessionLocks.getOrPut(userId) { Mutex() }.withLock { action() }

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
        withAccountSession(userId) { settingsStorage.forAccount(userId).updateData(transform) }
    }

    suspend fun updateActive(transform: (AccountSettings) -> AccountSettings) {
        val id = appStorage.activeUserId.first() ?: return
        updateForAccount(id, transform)
    }

    suspend fun bind(connectUrl: String, deviceName: String, androidId: String): Result<String> {
        val body = apiClient.bindDevice(connectUrl, deviceName, androidId).getOrElse { return Result.failure(it) }
        withAccountSession(body.userId) {
            settingsStorage.forAccount(body.userId).updateData {
                it.copy(
                    deviceToken = body.deviceToken,
                    deviceId = body.deviceId,
                    shortDeviceId = body.shortDeviceId,
                    deviceName = deviceName,
                    serverUrl = body.apiUrl,
                )
            }
            appStorage.saveBound(body.userId)
        }
        return Result.success(body.userId)
    }

    suspend fun unbind(userId: String): Result<Unit> {
        val account = settingsStorage.forAccount(userId).data.first()
        return apiClient.unbindDevice(account.deviceId, account.deviceToken, account.serverUrl)
    }

    internal suspend fun startDraining(userId: String): AccountSettings? = withAccountSession(userId) {
        if (appStorage.activeUserId.first() == userId || withContext(Dispatchers.IO) { userId !in accountIds }) {
            return@withAccountSession null
        }
        val settings = settingsForAccount(userId)
        queueStorage.forAccount(userId).replaceIncoming(emptyList())
        settings
    }

    internal suspend fun <T : Any> withDrainSession(
        userId: String,
        expected: AccountSettings,
        action: suspend () -> T,
    ): T? = withAccountSession(userId) {
        if (appStorage.activeUserId.first() == userId) return@withAccountSession null
        val current = settingsForAccount(userId)
        if (current.deviceToken != expected.deviceToken || current.deviceId != expected.deviceId ||
            current.serverUrl != expected.serverUrl
        ) return@withAccountSession null
        action()
    }

    /** Returns true when this worker can finish, including when the account has been rebound. */
    internal suspend fun finishDraining(userId: String, expected: AccountSettings, rejected: Boolean): Boolean =
        withDrainSession(userId, expected) {
            if (!rejected && !queueStorage.forAccount(userId).isEmpty()) return@withDrainSession false
            withContext(Dispatchers.IO) {
                queueStorage.forget(userId)
                settingsStorage.forget(userId)
            }
            true
        } ?: true
}
