package io.github.pavelshe11.smsagent.store

import androidx.annotation.StringRes
import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineBootstrapper
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.repository.AccountRepository
import io.github.pavelshe11.smsagent.data.AccountSettings
import io.github.pavelshe11.smsagent.data.AppStorage
import io.github.pavelshe11.smsagent.data.DeviceInfo
import io.github.pavelshe11.smsagent.data.GatewayWsClient
import io.github.pavelshe11.smsagent.data.GatewayWsClient.Status
import io.github.pavelshe11.smsagent.data.PendingIncomingSms
import io.github.pavelshe11.smsagent.data.PendingSmsStatus
import io.github.pavelshe11.smsagent.data.SmsPermissionChecker
import io.github.pavelshe11.smsagent.data.UnauthorizedException
import io.github.pavelshe11.smsagent.repository.SmsRepository
import io.github.pavelshe11.smsagent.repository.QueueTransfer
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.isActive
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.debounce
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.merge
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeMark
import kotlin.time.TimeSource

interface GatewayStore : Store<GatewayIntent, GatewayState, GatewayLabel>

/**
 * Фаза отвязки, ведёт снекбар. [IN_PROGRESS] и [DONE] — своя кнопка в настройках, показываются
 * на MainScreen; [DETACHED] — отвязка из веб-панели, её показывает уже экран привязки, потому
 * что MainScreen к этому моменту уносит навигация.
 */
enum class UnbindPhase { NONE, IN_PROGRESS, DONE, DETACHED }

sealed interface GatewayIntent {
    data object StartConnection : GatewayIntent
    data object StopConnection : GatewayIntent
    data class SaveServerUrl(val url: String) : GatewayIntent
    data class UpdateUrlDraft(val url: String) : GatewayIntent
    data object Unbind : GatewayIntent
}

data class GatewayState(
    val isConnected: Boolean = false,
    val connectionRequested: Boolean = false,
    val panelUrl: String = "",
    val isSendingEnabled: Boolean = true,
    val queueCount: Int = 0,
    val queueStatus: QueueStatus = QueueStatus.IDLE,
    val queueCapacity: Int = 0,
    val serverUrl: String? = null,
    val outgoingQueue: List<PendingSmsStatus> = emptyList(),
    val incomingQueue: List<PendingIncomingSms> = emptyList(),
    val deviceName: String = "",
    val agentId: String = "",
    val appVersion: String = "",
    val urlDraft: String = "",
    @param:StringRes val urlError: Int? = null,
    val drainingSessionsCount: Int = 0,
    val unbindPhase: UnbindPhase = UnbindPhase.NONE,
) {
    // LoggingStoreFactory (debug) логирует State через toString() на главном потоке при каждом
    // dispatch — очереди намеренно без лимита (SmsQueue.kt) и без сети могут разрастись до тысяч
    // записей, так что дефолтный toString с полным содержимым списков стабильно ловил ANR.
    override fun toString(): String =
        "GatewayState(isConnected=$isConnected, connectionRequested=$connectionRequested, panelUrl=$panelUrl, " +
            "isSendingEnabled=$isSendingEnabled, queueCount=$queueCount, queueStatus=$queueStatus, queueCapacity=$queueCapacity, serverUrl=$serverUrl, " +
            "outgoingQueue.size=${outgoingQueue.size}, incomingQueue.size=${incomingQueue.size}, deviceName=$deviceName, " +
            "agentId=$agentId, appVersion=$appVersion, urlDraft=$urlDraft, urlError=$urlError, " +
            "drainingSessionsCount=$drainingSessionsCount, unbindPhase=$unbindPhase)"
}

/** Лейблов у стора нет: навигация подписана на activeUserId, а не на разовые события. */
sealed interface GatewayLabel

private sealed interface GatewayMsg {
    data class QueueStatusUpdated(val status: QueueStatus) : GatewayMsg
    data class ConnectionChanged(val isConnected: Boolean) : GatewayMsg
    data class ConnectionRequestedChanged(val connectionRequested: Boolean) : GatewayMsg
    data class PanelUrlUpdated(val url: String) : GatewayMsg
    data class SendingEnabledUpdated(val isActive: Boolean) : GatewayMsg
    data class QueueCountUpdated(val count: Int) : GatewayMsg
    data class QueueCapacityUpdated(val capacity: Int) : GatewayMsg
    data class OutgoingQueueUpdated(val items: List<PendingSmsStatus>) : GatewayMsg {
        override fun toString(): String = "OutgoingQueueUpdated(items.size=${items.size})"
    }
    data class IncomingQueueUpdated(val items: List<PendingIncomingSms>) : GatewayMsg {
        override fun toString(): String = "IncomingQueueUpdated(items.size=${items.size})"
    }
    data class DeviceInfoLoaded(
        val serverUrl: String?,
        val deviceName: String,
        val agentId: String,
        val appVersion: String,
    ) : GatewayMsg
    data class UrlDraftUpdated(val url: String) : GatewayMsg
    data class UrlErrorUpdated(@param:StringRes val error: Int?) : GatewayMsg
    data class DrainingSessionsCountUpdated(val count: Int) : GatewayMsg
    data class UnbindPhaseChanged(val phase: UnbindPhase) : GatewayMsg
}

private sealed interface GatewayAction {
    data class QueueTransferChanged(val transfer: QueueTransfer) : GatewayAction
    data class DeviceInfoLoaded(
        val serverUrl: String?,
        val deviceName: String,
        val agentId: String,
        val appVersion: String,
    ) : GatewayAction
    data class QueueCountChanged(val count: Int) : GatewayAction
    data class OutgoingQueueChanged(val items: List<PendingSmsStatus>) : GatewayAction {
        override fun toString(): String = "OutgoingQueueChanged(items.size=${items.size})"
    }
    data class IncomingQueueChanged(val items: List<PendingIncomingSms>) : GatewayAction {
        override fun toString(): String = "IncomingQueueChanged(items.size=${items.size})"
    }
    data class PanelUrlChanged(val url: String) : GatewayAction
    data class SendingEnabledChanged(val isEnabled: Boolean) : GatewayAction
    data class ConnectionStatusChanged(val isConnected: Boolean) : GatewayAction
    data class ConnectionRequestedRestored(val value: Boolean) : GatewayAction
    data class QueueCapacityChanged(val capacity: Int) : GatewayAction
    data class ResumeDraining(val userId: String) : GatewayAction
    data class AccountDetached(val wasBound: Boolean) : GatewayAction
    data object AccountChanged : GatewayAction
}

private class GatewayBootstrapper(
    private val accountRepository: AccountRepository,
    private val smsRepository: SmsRepository,
    private val storage: AppStorage,
    private val deviceInfo: DeviceInfo,
    private val wsClient: GatewayWsClient,
) : CoroutineBootstrapper<GatewayAction>() {
    override fun invoke() {
        scope.launch {
            combine(storage.activeUserId, smsRepository.queueTransfers) { userId, transfers ->
                transfers[userId] ?: QueueTransfer()
            }.collect { transfer ->
                dispatch(GatewayAction.QueueTransferChanged(transfer))
            }
        }
        scope.launch {
            accountRepository.activeSettings.collect { settings ->
                val appVersion = deviceInfo.getAppVersion()
                dispatch(GatewayAction.DeviceInfoLoaded(
                    serverUrl = settings?.serverUrl,
                    deviceName = settings?.deviceName ?: "",
                    agentId = settings?.shortDeviceId ?: "",
                    appVersion = appVersion,
                ))
            }
        }
        scope.launch {
            smsRepository.activeOutgoing.collect { items ->
                dispatch(GatewayAction.QueueCountChanged(items.count { it.status.isPending }))
                dispatch(GatewayAction.OutgoingQueueChanged(items))
            }
        }
        scope.launch {
            smsRepository.activeIncoming.collect { items ->
                dispatch(GatewayAction.IncomingQueueChanged(items))
            }
        }
        scope.launch {
            accountRepository.activeSettings.collect { settings ->
                dispatch(GatewayAction.PanelUrlChanged(settings?.panelUrl ?: ""))
                dispatch(GatewayAction.SendingEnabledChanged(settings?.isSendingEnabled ?: true))
                dispatch(GatewayAction.QueueCapacityChanged(settings?.queueCapacity ?: 0))
            }
        }
        scope.launch {
            wsClient.status.collect { status ->
                dispatch(GatewayAction.ConnectionStatusChanged(status == Status.CONNECTED))
            }
        }
        scope.launch {
            storage.connectionRequested.collect { value ->
                dispatch(GatewayAction.ConnectionRequestedRestored(value))
            }
        }
        // WHY: подписка, а не разовый снимок. Тогда и ручная отвязка, и 401 приводят к одному
        // и тому же: activeUserId изменился → соединение гасим, осиротевшие очереди дренируем.
        scope.launch {
            // wasBound отличает отвязку от холодного старта: непривязанное приложение тоже
            // отдаёт null первой же эмиссией, и без этого оно каждый запуск сообщало бы
            // пользователю, что устройство только что отвязали.
            var wasBound = false
            var previousUserId: String? = null
            storage.activeUserId.collect { activeUserId ->
                if (previousUserId != null && activeUserId != null && previousUserId != activeUserId) {
                    dispatch(GatewayAction.AccountChanged)
                }
                previousUserId = activeUserId
                if (activeUserId == null) dispatch(GatewayAction.AccountDetached(wasBound))
                wasBound = activeUserId != null
                // accountIds читает filesDir — не на главном потоке, на котором живёт scope.
                val orphaned = withContext(Dispatchers.IO) {
                    accountRepository.accountIds.filter { it != activeUserId }
                }
                orphaned.forEach { userId -> dispatch(GatewayAction.ResumeDraining(userId)) }
            }
        }
    }
}

private class GatewayExecutor(
    private val wsClient: GatewayWsClient,
    private val storage: AppStorage,
    private val smsRepository: SmsRepository,
    private val accountRepository: AccountRepository,
    private val smsPermissionChecker: SmsPermissionChecker,
) : CoroutineExecutor<GatewayIntent, GatewayAction, GatewayState, GatewayMsg, GatewayLabel>() {

    private val connectionMutex = Mutex()
    @Volatile private var connectionEpoch = 0L

    // Маркер потребляет событие отвязки; finally локальной операции может выполниться раньше.
    private var suppressNextDetachNotice = false

    private var queueTransfer = QueueTransfer()
    private var targetQueueStatus = QueueStatus.IDLE
    private var queueStatusJob: Job? = null

    override fun executeAction(action: GatewayAction) {
        when (action) {
            is GatewayAction.QueueTransferChanged -> queueTransfer = action.transfer
            is GatewayAction.DeviceInfoLoaded -> dispatch(
                GatewayMsg.DeviceInfoLoaded(action.serverUrl, action.deviceName, action.agentId, action.appVersion)
            )
            is GatewayAction.QueueCountChanged -> dispatch(GatewayMsg.QueueCountUpdated(action.count))
            is GatewayAction.OutgoingQueueChanged -> dispatch(GatewayMsg.OutgoingQueueUpdated(action.items))
            is GatewayAction.IncomingQueueChanged -> dispatch(GatewayMsg.IncomingQueueUpdated(action.items))
            is GatewayAction.PanelUrlChanged -> dispatch(GatewayMsg.PanelUrlUpdated(action.url))
            is GatewayAction.SendingEnabledChanged -> dispatch(GatewayMsg.SendingEnabledUpdated(action.isEnabled))
            is GatewayAction.ConnectionStatusChanged ->
                onConnectionStatusChanged(action.isConnected)
            is GatewayAction.ConnectionRequestedRestored -> {
                if (action.value) {
                    startConnection(persistRequest = false)
                } else if (state().connectionRequested) {
                    scope.launch { disconnect() }
                }
            }
            is GatewayAction.QueueCapacityChanged -> dispatch(GatewayMsg.QueueCapacityUpdated(action.capacity))
            is GatewayAction.ResumeDraining -> launchDrainWorker(action.userId)
            GatewayAction.AccountChanged -> scope.launch { wsClient.disconnect() }
            is GatewayAction.AccountDetached -> scope.launch {
                onAccountDetached(action.wasBound)
            }
        }
        updateQueueStatus()
    }

    private fun updateQueueStatus() {
        val status = queueStatus(state(), queueTransfer)
        if (status == targetQueueStatus) return
        targetQueueStatus = status
        queueStatusJob?.cancel()
        queueStatusJob = null
        if (status == QueueStatus.SYNCING) {
            // Short requests should not flash; completion and errors still arrive immediately.
            queueStatusJob = scope.launch {
                delay(250.milliseconds)
                dispatch(GatewayMsg.QueueStatusUpdated(status))
            }
        } else {
            dispatch(GatewayMsg.QueueStatusUpdated(status))
        }
    }

    override fun executeIntent(intent: GatewayIntent) {
        when (intent) {
            GatewayIntent.StartConnection -> startConnection()
            GatewayIntent.StopConnection -> scope.launch { stopConnection() }
            is GatewayIntent.SaveServerUrl -> scope.launch { saveServerUrlAndReconnect(intent.url) }
            is GatewayIntent.UpdateUrlDraft -> {
                dispatch(GatewayMsg.UrlDraftUpdated(intent.url))
                dispatch(GatewayMsg.UrlErrorUpdated(null))
            }
            GatewayIntent.Unbind -> scope.launch { unbindLocally() }
        }
    }

    private fun startConnection(persistRequest: Boolean = true) {
        if (state().connectionRequested) return
        dispatch(GatewayMsg.ConnectionRequestedChanged(true))
        val epoch = ++connectionEpoch
        if (persistRequest) scope.launch { storage.saveConnectionRequested(true) }
        scope.launch(Dispatchers.Default) {
            connectionMutex.withLock {
                if (wsClient.status.value != Status.CONNECTED) {
                    runConnectionLoop(epoch)
                }
            }
        }
    }

    private suspend fun runConnectionLoop(epoch: Long) {
        var attempt = 0
        while (state().connectionRequested && connectionEpoch == epoch) {
            val userId = storage.activeUserId.first()
            val account = userId?.let { accountRepository.settingsForAccount(it) }
            if (!state().connectionRequested || connectionEpoch != epoch) return
            val riskAccepted = storage.riskAccepted.first()
            val smsGranted = smsPermissionChecker.isSmsGranted()
            if (account == null || account.deviceToken.isEmpty() || account.serverUrl.isEmpty() || !riskAccepted || !smsGranted) {
                delay(5_000.milliseconds)
                continue
            }
            var connectedAt: TimeMark? = null
            try {
                // Настройки перечитываются каждым витком — этого и хватает, чтобы смена
                // адреса в настройках подхватилась после разрыва текущей сессии.
                val isCurrentAccount: suspend () -> Boolean = {
                    state().connectionRequested && connectionEpoch == epoch &&
                        storage.activeUserId.first() == userId &&
                        accountRepository.settingsForAccount(userId!!).let {
                            it.serverUrl == account.serverUrl && it.deviceToken == account.deviceToken
                        } && state().connectionRequested && connectionEpoch == epoch
                }
                if (!isCurrentAccount()) continue
                wsClient.connect(account.serverUrl, account.deviceToken, synchronizeBeforeReady = {
                    while (true) {
                        if (!isCurrentAccount()) throw CancellationException("Account changed")
                        val result = smsRepository.synchronizeBeforeReady(userId!!)
                        val error = result.exceptionOrNull()
                        if (error is CancellationException) throw error
                        if (error is UnauthorizedException) {
                            storage.clearBound(userId!!) {
                                accountRepository.settingsForAccount(userId).let {
                                    it.serverUrl == account.serverUrl && it.deviceToken == account.deviceToken
                                }
                            }
                            throw error
                        }
                        if (result.isSuccess) {
                            if (!isCurrentAccount()) throw CancellationException("Account changed")
                            break
                        }
                        delay(SYNC_RETRY)
                    }
                }, isCurrentAccount = isCurrentAccount, userId = userId!!)
                connectedAt = TimeSource.Monotonic.markNow()
                wsClient.status.first { it == Status.DISABLE }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                // connection lost — wait before reconnecting
            } finally {
                // сервер разорвал живое соединение (например, переподключение из панели) —
                // начинаем отсчёт задержек заново, чтобы вернуться почти мгновенно
                if ((connectedAt?.elapsedNow() ?: 0.seconds) >= STABLE_CONNECTION) attempt = 0
            }
            delay(RECONNECT_DELAYS[attempt.coerceAtMost(RECONNECT_DELAYS.lastIndex)].milliseconds)
            attempt++
        }
    }

    /**
     * Досылка очереди активного аккаунта — единственный выход в сеть по SMS-данным.
     * Воркер живёт ровно одну сессию: поднимается на CONNECTED, отменяется на разрыве,
     * недосланное остаётся на диске до следующего подключения.
     */
    private var syncJob: Job? = null

    private fun onConnectionStatusChanged(isConnected: Boolean) {
        dispatch(GatewayMsg.ConnectionChanged(isConnected))
        syncJob?.cancel()
        syncJob = null
        if (!isConnected) return
        syncJob = scope.launch(Dispatchers.IO) {
            val userId = storage.activeUserId.first() ?: return@launch
            wsClient.ready.first { it }
            syncTriggers(smsRepository.activeOutgoing, smsRepository.activeIncoming, retry = SYNC_RETRY)
                .collect {
                    if (storage.activeUserId.first() != userId) return@collect
                    smsRepository.syncAll(userId)
                }
        }
    }

    private suspend fun stopConnection() {
        disconnect()
        storage.saveConnectionRequested(false)
    }

    private suspend fun disconnect() {
        connectionEpoch++
        dispatch(GatewayMsg.ConnectionRequestedChanged(false))
        wsClient.disconnect()
    }

    private suspend fun saveServerUrlAndReconnect(url: String) {
        val error = validateUrl(url)
        if (error != null) {
            withContext(Dispatchers.Main) {
                dispatch(GatewayMsg.UrlErrorUpdated(error))
            }
            return
        }
        val trimmed = url.trim()
        accountRepository.updateActive { it.copy(serverUrl = trimmed) }
        withContext(Dispatchers.Main) {
            dispatch(GatewayMsg.UrlErrorUpdated(null))
            dispatch(GatewayMsg.UrlDraftUpdated(trimmed))
        }
        // Существующий цикл перечитает адрес; отключённый шлюз сам не запустится.
        wsClient.disconnect()
    }

    private suspend fun onAccountDetached(wasBound: Boolean) {
        if (storage.activeUserId.first() != null) return
        if (state().connectionRequested || !wasBound) disconnect()
        if (suppressNextDetachNotice) {
            suppressNextDetachNotice = false
            return
        }
        if (!wasBound) return

        // shortcut: уведомление исчезает по таймеру, менять при отдельной доработке показа.
        dispatch(GatewayMsg.UnbindPhaseChanged(UnbindPhase.DETACHED))
        delay(DETACHED_NOTICE_DWELL)
        dispatch(GatewayMsg.UnbindPhaseChanged(UnbindPhase.NONE))
    }

    private suspend fun unbindLocally() {
        if (state().unbindPhase == UnbindPhase.IN_PROGRESS || state().unbindPhase == UnbindPhase.DONE) return
        val userId = storage.activeUserId.first() ?: return
        // Отвязка занимает до UNBIND_NOTIFY_TIMEOUT и всё это время экран стоит мёртвый —
        // флаг поднимает снекбар с крутилкой, пока навигация не сменит экран на привязку.
        suppressNextDetachNotice = true
        dispatch(GatewayMsg.UnbindPhaseChanged(UnbindPhase.IN_PROGRESS))
        try {
            disconnect()
            val account = accountRepository.settingsForAccount(userId)
            // Единственное действие, которое сеть не гейтит: пользователь нажал кнопку и должен
            // получить результат. Уведомление сервера — best-effort; не дошло — устройство
            // останется в веб-панели, и об этом предупреждает лист подтверждения.
            // Таймаут свой: у HttpClient его нет, и на погашенном сервере пользователь смотрел бы
            // в зависший лист все дефолтные 10 с connect + 10 с read.
            withTimeoutOrNull(UNBIND_NOTIFY_TIMEOUT) { accountRepository.unbind(userId) }
            dispatch(GatewayMsg.UnbindPhaseChanged(UnbindPhase.DONE))
            // Галочка отыгрывает, пока экран ещё жив: clearBound уносит MainScreen
            // вместе со снекбаром, и после него показывать успех уже негде.
            delay(UNBIND_SUCCESS_DWELL)
            storage.clearBound(userId) {
                accountRepository.settingsForAccount(userId).deviceToken == account.deviceToken
            }
        } finally {
            // Гасим всегда: и чтобы сорвавшаяся отвязка не оставила крутилку висеть навсегда,
            // и чтобы после повторной привязки снекбар не вернулся с галочкой от прошлой.
            dispatch(GatewayMsg.UnbindPhaseChanged(UnbindPhase.NONE))
        }
    }

    // Drain worker registration and state dispatch run on the store's main scope.
    private val drainingUserIds = mutableSetOf<String>()
    private val drainRequestedAgain = mutableSetOf<String>()

    private fun launchDrainWorker(userId: String) {
        if (!drainingUserIds.add(userId)) {
            drainRequestedAgain.add(userId)
            return
        }
        scope.launch(start = CoroutineStart.UNDISPATCHED) {
            try {
                dispatch(GatewayMsg.DrainingSessionsCountUpdated(drainingUserIds.size))
                var session: AccountSettings? = null
                while (true) {
                    try {
                        val current = session ?: accountRepository.startDraining(userId) ?: break
                        session = current
                        if (accountRepository.finishDraining(userId, current, rejected = false)) break
                        val failure = smsRepository.flush(userId, current).exceptionOrNull()
                        if (failure is CancellationException) throw failure
                        if (accountRepository.finishDraining(userId, current, rejected = failure is UnauthorizedException)) break
                    } catch (error: CancellationException) {
                        throw error
                    } catch (_: Exception) {
                        // Disk failures affect this account only. Retry its pass after the same delay.
                    }
                    delay(5_000.milliseconds)
                }
            } finally {
                drainingUserIds.remove(userId)
                dispatch(GatewayMsg.DrainingSessionsCountUpdated(drainingUserIds.size))
                if (drainRequestedAgain.remove(userId) && scope.isActive) launchDrainWorker(userId)
            }
        }
    }

    private companion object {
        /** Пауза перед попыткой N: две быстрые, дальше экспоненциальный рост до потолка. */
        val RECONNECT_DELAYS = listOf(300L, 300L, 1_000L, 2_000L, 4_000L, 6_000L)

        /** Соединение, прожившее меньше этого, считаем неудачным — счётчик не сбрасываем. */
        val STABLE_CONNECTION = 5.seconds

        /** Повтор досылки внутри живой сессии: упавший запрос очередь не меняет и сам себя не повторит. */
        val SYNC_RETRY = 15.seconds

        /** Сколько ждём уведомления сервера об отвязке, прежде чем отвязаться локально. */
        val UNBIND_NOTIFY_TIMEOUT = 3.seconds

        /**
         * Сколько снекбар живёт после отвязки: 1370 мс на саму анимацию разрыва плюс время
         * прочитать подпись. Меньше — навигация срежет цепь на середине.
         */
        val UNBIND_SUCCESS_DWELL = 1_900.milliseconds

        /** Отвязка из панели приходит неожиданно — на чтение нужно больше, чем на свою. */
        val DETACHED_NOTICE_DWELL = 3.seconds
    }
}

@StringRes
private fun validateUrl(url: String): Int? {
    val trimmed = url.trim()
    if (trimmed.isEmpty()) return R.string.settings_url_required
    if (trimmed.contains(' ')) return R.string.settings_url_spaces
    if (!trimmed.startsWith("http://") && !trimmed.startsWith("https://")) {
        return R.string.settings_url_scheme
    }
    return null
}

private object GatewayReducer : Reducer<GatewayState, GatewayMsg> {
    override fun GatewayState.reduce(msg: GatewayMsg): GatewayState = when (msg) {
        is GatewayMsg.QueueStatusUpdated -> copy(queueStatus = msg.status)
        is GatewayMsg.ConnectionChanged -> copy(isConnected = msg.isConnected)
        is GatewayMsg.ConnectionRequestedChanged -> copy(connectionRequested = msg.connectionRequested)
        is GatewayMsg.PanelUrlUpdated -> copy(panelUrl = msg.url)
        is GatewayMsg.SendingEnabledUpdated -> copy(isSendingEnabled = msg.isActive)
        is GatewayMsg.QueueCountUpdated -> copy(queueCount = msg.count)
        is GatewayMsg.QueueCapacityUpdated -> copy(queueCapacity = msg.capacity)
        is GatewayMsg.OutgoingQueueUpdated -> copy(outgoingQueue = msg.items)
        is GatewayMsg.IncomingQueueUpdated -> copy(incomingQueue = msg.items)
        is GatewayMsg.DeviceInfoLoaded -> copy(
            serverUrl = msg.serverUrl,
            deviceName = msg.deviceName,
            agentId = msg.agentId,
            appVersion = msg.appVersion,
            urlDraft = msg.serverUrl ?: "",
        )
        is GatewayMsg.UrlDraftUpdated -> copy(urlDraft = msg.url)
        is GatewayMsg.UrlErrorUpdated -> copy(urlError = msg.error)
        is GatewayMsg.DrainingSessionsCountUpdated -> copy(drainingSessionsCount = msg.count)
        is GatewayMsg.UnbindPhaseChanged -> copy(unbindPhase = msg.phase)
    }
}

fun StoreFactory.createGatewayStore(
    wsClient: GatewayWsClient,
    appStorage: AppStorage,
    deviceInfo: DeviceInfo,
    smsRepository: SmsRepository,
    accountRepository: AccountRepository,
    smsPermissionChecker: SmsPermissionChecker,
): GatewayStore =
    object : GatewayStore, Store<GatewayIntent, GatewayState, GatewayLabel> by create(
        name = "GatewayStore",
        initialState = GatewayState(),
        bootstrapper = GatewayBootstrapper(accountRepository, smsRepository, appStorage, deviceInfo, wsClient),
        executorFactory = {
            GatewayExecutor(wsClient, appStorage, smsRepository, accountRepository, smsPermissionChecker)
        },
        reducer = GatewayReducer,
    ) {}

/**
 * Когда воркеру просыпаться: на каждое изменение любой из очередей и раз в [retry] на случай
 * запроса, упавшего по сети, — он очередь не меняет и сам себя не разбудит. [debounceWindow]
 * гасит стартовый залп (обе очереди отдают текущее значение сразу при подписке) и правки,
 * которые syncAll вносит сам.
 */
internal fun syncTriggers(
    outgoing: Flow<*>,
    incoming: Flow<*>,
    retry: Duration,
    debounceWindow: Duration = 2000.milliseconds,
): Flow<Unit> = merge(
    outgoing.map { },
    incoming.map { },
    // ponytail: фиксированный интервал без backoff — внутри живой сессии хватает.
    flow { while (true) { emit(Unit); delay(retry) } },
).debounce(debounceWindow)
