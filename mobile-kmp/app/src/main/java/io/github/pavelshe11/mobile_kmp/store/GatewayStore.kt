package io.github.pavelshe11.mobile_kmp.store

import android.util.Log
import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineBootstrapper
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.data.DeviceInfo
import io.github.pavelshe11.mobile_kmp.data.GatewayApiClient
import io.github.pavelshe11.mobile_kmp.data.GatewayWsClient
import io.github.pavelshe11.mobile_kmp.data.GatewayWsClient.Status
import io.github.pavelshe11.mobile_kmp.data.SendSmsTask
import io.github.pavelshe11.mobile_kmp.data.SmsActivityItem
import io.github.pavelshe11.mobile_kmp.data.SmsSender
import io.github.pavelshe11.mobile_kmp.data.SmsRepository
import io.github.pavelshe11.mobile_kmp.data.ServerConfig
import io.github.pavelshe11.mobile_kmp.data.DeviceState
import io.github.pavelshe11.mobile_kmp.data.WsRouter
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.decodeFromJsonElement
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlin.time.Duration.Companion.milliseconds

interface GatewayStore : Store<GatewayStore.Intent, GatewayStore.State, GatewayStore.Label> {

    sealed interface Intent {
        data object StartConnection : Intent
        data object StopConnection : Intent
        data class SaveServerUrl(val url: String) : Intent
        data class UpdateUrlDraft(val url: String) : Intent
        data object Unbind : Intent
    }

    data class State(
        val isConnected: Boolean = false,
        val connectionRequested: Boolean = false,
        val panelUrl: String = "",
        val isSendingEnabled: Boolean = true,
        val queueCount: Int = 0,
        val serverUrl: String = "",
        val recentActivity: List<SmsActivityItem> = emptyList(),
        val deviceName: String = "",
        val agentId: String = "",
        val appVersion: String = "",
        val urlDraft: String = "",
        val urlError: String? = null,
    )

    sealed interface Label {
        data object Unbound : Label
    }
}

private sealed interface GatewayMsg {
    data class ConnectionChanged(val isConnected: Boolean) : GatewayMsg
    data class ConnectionRequestedChanged(val connectionRequested: Boolean) : GatewayMsg
    data class PanelUrlUpdated(val url: String) : GatewayMsg
    data class SendingEnabledUpdated(val isActive: Boolean) : GatewayMsg
    data class QueueCountUpdated(val count: Int) : GatewayMsg
    data class ServerUrlUpdated(val url: String) : GatewayMsg
    data class RecentActivityUpdated(val items: List<SmsActivityItem>) : GatewayMsg
    data class DeviceInfoLoaded(
        val serverUrl: String,
        val deviceName: String,
        val agentId: String,
        val appVersion: String,
    ) : GatewayMsg
    data class UrlDraftUpdated(val url: String) : GatewayMsg
    data class UrlErrorUpdated(val error: String?) : GatewayMsg
}

private sealed interface GatewayAction {
    data class DeviceInfoLoaded(
        val serverUrl: String,
        val deviceName: String,
        val agentId: String,
        val appVersion: String,
    ) : GatewayAction
    data class QueueCountChanged(val count: Int) : GatewayAction
    data class RecentActivityChanged(val items: List<SmsActivityItem>) : GatewayAction
}

private class GatewayBootstrapper(
    private val storage: AppStorage,
    private val deviceInfo: DeviceInfo,
    private val smsSender: SmsSender,
) : CoroutineBootstrapper<GatewayAction>() {
    override fun invoke() {
        scope.launch {
            val serverUrl = storage.serverUrl.first() ?: ""
            val deviceName = storage.deviceName.first() ?: ""
            val agentId = storage.shortDeviceId.first() ?: ""
            val appVersion = deviceInfo.getAppVersion()
            dispatch(GatewayAction.DeviceInfoLoaded(serverUrl, deviceName, agentId, appVersion))
        }
        scope.launch {
            smsSender.activeSendsCount.collect { count ->
                dispatch(GatewayAction.QueueCountChanged(count))
            }
        }
        scope.launch {
            smsSender.recentActivity.collect { items ->
                dispatch(GatewayAction.RecentActivityChanged(items))
            }
        }
    }
}

private class GatewayExecutor(
    private val wsClient: GatewayWsClient,
    private val storage: AppStorage,
    private val deviceInfo: DeviceInfo,
    private val smsSender: SmsSender,
    private val smsRepository: SmsRepository,
    private val apiClient: GatewayApiClient,
) : CoroutineExecutor<GatewayStore.Intent, GatewayAction, GatewayStore.State, GatewayMsg, GatewayStore.Label>() {

    companion object {
        const val TAG = "GatewayExecutor"
    }

    private val json = Json { ignoreUnknownKeys = true }
    private val mutex = Mutex()

    override fun executeAction(action: GatewayAction) {
        when (action) {
            is GatewayAction.DeviceInfoLoaded -> dispatch(
                GatewayMsg.DeviceInfoLoaded(action.serverUrl, action.deviceName, action.agentId, action.appVersion)
            )
            is GatewayAction.QueueCountChanged -> dispatch(GatewayMsg.QueueCountUpdated(action.count))
            is GatewayAction.RecentActivityChanged -> dispatch(GatewayMsg.RecentActivityUpdated(action.items))
        }
    }

    override fun executeIntent(intent: GatewayStore.Intent) {
        when (intent) {
            GatewayStore.Intent.StartConnection -> startConnection()
            GatewayStore.Intent.StopConnection -> scope.launch { stopConnection() }
            is GatewayStore.Intent.SaveServerUrl -> scope.launch { saveServerUrl(intent.url) }
            is GatewayStore.Intent.UpdateUrlDraft -> {
                dispatch(GatewayMsg.UrlDraftUpdated(intent.url))
                dispatch(GatewayMsg.UrlErrorUpdated(null))
            }
            GatewayStore.Intent.Unbind -> scope.launch { unbind() }
        }
    }

    //TODO: Очень плохой метод.
    // 1) Нужно роутинг WS вынести в отдельную сущность и переработать логику в этой части.
    // 2) Нужно отказаться от цикла (Здесь цикл повторно проверяет параметры от которых зависит подключение и при их корректность выполняет подключение, нужно переработать через реактивность)
    // 3) Нужно вынести heartbeat (А лучше подумать над тем, как сделать его реактивным)
    // final: Этот метод должен только пытаться создать соединение и обрабатываться ошибки связанные с ним
    private fun startConnection() {
        scope.launch(Dispatchers.Default) {
            mutex.withLock {
                if (wsClient.status.value == Status.CONNECTED) {
                    return@withLock
                }
                withContext(Dispatchers.Main) {
                    dispatch(GatewayMsg.ConnectionRequestedChanged(true))
                }
                while (state().connectionRequested) {
                    val token = storage.deviceToken.first()
                    val apiUrl = storage.serverUrl.first()
                    if (token == null || apiUrl == null) {
                        delay(5_000)
                        continue
                    }
                    withContext(Dispatchers.Main) {
                        dispatch(GatewayMsg.ServerUrlUpdated(apiUrl))
                    }

                    try {
                        val router = WsRouter()
                            .on("task:send_sms") { data ->
                                val task = json.decodeFromJsonElement<SendSmsTask>(data)
                                smsSender.send(task)
                            }.on("server:config") { data: JsonElement ->
                                val config = json.decodeFromJsonElement<ServerConfig>(data)
                                scope.launch {
                                    storage.savePanelUrl(config.panelUrl)
                                    if (config.version.isNotEmpty()) storage.saveServerVersion(config.version)
                                    withContext(Dispatchers.Main) {
                                        dispatch(GatewayMsg.PanelUrlUpdated(config.panelUrl))
                                    }
                                }
                            }.on("server:device_state") { data: JsonElement ->
                                val state = json.decodeFromJsonElement<DeviceState>(data)
                                scope.launch {
                                    withContext(Dispatchers.Main) {
                                        dispatch(GatewayMsg.SendingEnabledUpdated(state.isActive))
                                    }
                                }
                            }.on("command:restart") { _: JsonElement ->
                                scope.launch { wsClient.disconnect() }
                            }
                        wsClient.connect(apiUrl, token, router)
                        withContext(Dispatchers.Main) {
                            dispatch(GatewayMsg.ConnectionChanged(true))
                        }
                        scope.launch { smsRepository.syncAll() }
                        while (wsClient.status.value == Status.CONNECTED) {
                            wsClient.send(
                                GatewayWsClient.Command.Heartbeat(
                                    battery = deviceInfo.getBatteryLevel(),
                                    isCharging = deviceInfo.isCharging(),
                                    simList = deviceInfo.getSimList().map {
                                        GatewayWsClient.SimInfo(it.slot, it.operator)
                                    },
                                    agentVersion = deviceInfo.getAppVersion(),
                                    androidVersion = deviceInfo.getAndroidVersion(),
                                )
                            )
                            delay(30_000.milliseconds)
                        }
                    } catch (e: CancellationException) {
                        throw e
                    } catch (_: Exception) {
                        // connection lost — wait before reconnecting
                    }

                    withContext(Dispatchers.Main) {
                        dispatch(GatewayMsg.ConnectionChanged(false))
                    }
                    delay(5_000.milliseconds)
                }
            }
            Log.d(TAG, "startConnection: end")
        }
    }

    private suspend fun stopConnection() {
        dispatch(GatewayMsg.ConnectionRequestedChanged(false))
        wsClient.disconnect()
        withContext(Dispatchers.Main) {
            dispatch(GatewayMsg.ConnectionChanged(false))
        }
    }

    private suspend fun saveServerUrl(url: String) {
        val error = validateUrl(url)
        if (error != null) {
            withContext(Dispatchers.Main) {
                dispatch(GatewayMsg.UrlErrorUpdated(error))
            }
            return
        }
        val trimmed = url.trim()
        storage.saveServerUrl(trimmed)
        withContext(Dispatchers.Main) {
            dispatch(GatewayMsg.UrlErrorUpdated(null))
            dispatch(GatewayMsg.UrlDraftUpdated(trimmed))
        }
        stopConnection()
        startConnection()
    }

    private suspend fun unbind() {
        dispatch(GatewayMsg.ConnectionRequestedChanged(false))
        wsClient.disconnect()
        withContext(Dispatchers.Main) {
            dispatch(GatewayMsg.ConnectionChanged(false))
        }
        val apiUrl = storage.serverUrl.first()
        val deviceId = storage.deviceId.first()
        val token = storage.deviceToken.first()
        if (apiUrl != null && deviceId != null && token != null) {
            apiClient.deleteDevice(apiUrl, deviceId, token)
        }
        storage.clearDevice()
        publish(GatewayStore.Label.Unbound)
    }
}

private fun validateUrl(url: String): String? {
    val trimmed = url.trim()
    if (trimmed.isEmpty()) return "Адрес не может быть пустым"
    if (trimmed.contains(' ')) return "Адрес не должен содержать пробелы"
    if (!trimmed.startsWith("http://") && !trimmed.startsWith("https://")) {
        return "Адрес должен начинаться с http:// или https://"
    }
    return null
}

private object GatewayReducer : Reducer<GatewayStore.State, GatewayMsg> {
    override fun GatewayStore.State.reduce(msg: GatewayMsg): GatewayStore.State = when (msg) {
        is GatewayMsg.ConnectionChanged -> copy(isConnected = msg.isConnected)
        is GatewayMsg.ConnectionRequestedChanged -> copy(connectionRequested = msg.connectionRequested)
        is GatewayMsg.PanelUrlUpdated -> copy(panelUrl = msg.url)
        is GatewayMsg.SendingEnabledUpdated -> copy(isSendingEnabled = msg.isActive)
        is GatewayMsg.QueueCountUpdated -> copy(queueCount = msg.count)
        is GatewayMsg.ServerUrlUpdated -> copy(serverUrl = msg.url)
        is GatewayMsg.RecentActivityUpdated -> copy(recentActivity = msg.items)
        is GatewayMsg.DeviceInfoLoaded -> copy(
            serverUrl = msg.serverUrl,
            deviceName = msg.deviceName,
            agentId = msg.agentId,
            appVersion = msg.appVersion,
            urlDraft = msg.serverUrl,
        )
        is GatewayMsg.UrlDraftUpdated -> copy(urlDraft = msg.url)
        is GatewayMsg.UrlErrorUpdated -> copy(urlError = msg.error)
    }
}

fun StoreFactory.createGatewayStore(
    wsClient: GatewayWsClient,
    storage: AppStorage,
    deviceInfo: DeviceInfo,
    smsSender: SmsSender,
    smsRepository: SmsRepository,
    apiClient: GatewayApiClient,
): GatewayStore =
    object : GatewayStore, Store<GatewayStore.Intent, GatewayStore.State, GatewayStore.Label> by create(
        name = "GatewayStore",
        initialState = GatewayStore.State(),
        bootstrapper = GatewayBootstrapper(storage, deviceInfo, smsSender),
        executorFactory = {
            GatewayExecutor(wsClient, storage, deviceInfo, smsSender, smsRepository, apiClient)
        },
        reducer = GatewayReducer,
    ) {}
