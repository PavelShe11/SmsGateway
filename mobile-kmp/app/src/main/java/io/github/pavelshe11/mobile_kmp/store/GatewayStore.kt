package io.github.pavelshe11.mobile_kmp.store

import android.util.Log
import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.data.DeviceInfo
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
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

interface GatewayStore : Store<GatewayStore.Intent, GatewayStore.State, Nothing> {

    sealed interface Intent {
        data object StartConnection : Intent
        data object StopConnection : Intent
    }

    data class State(
        val isConnected: Boolean = false,
        val connectionRequested: Boolean = false,
        val panelUrl: String = "",
        val isSendingEnabled: Boolean = true,
        val queueCount: Int = 0,
        val serverUrl: String = "",
        val recentActivity: List<SmsActivityItem> = emptyList(),
    )
}

private sealed interface GatewayMsg {
    data class ConnectionChanged(val isConnected: Boolean) : GatewayMsg
    data class ConnectionRequestedChanged(val connectionRequested: Boolean) : GatewayMsg
    data class PanelUrlUpdated(val url: String) : GatewayMsg
    data class SendingEnabledUpdated(val isActive: Boolean) : GatewayMsg
    data class QueueCountUpdated(val count: Int) : GatewayMsg
    data class ServerUrlUpdated(val url: String) : GatewayMsg
    data class RecentActivityUpdated(val items: List<SmsActivityItem>) : GatewayMsg
}

private class GatewayExecutor(
    private val wsClient: GatewayWsClient,
    private val storage: AppStorage,
    private val deviceInfo: DeviceInfo,
    private val smsSender: SmsSender,
    private val smsRepository: SmsRepository,
) : CoroutineExecutor<GatewayStore.Intent, Nothing, GatewayStore.State, GatewayMsg, Nothing>() {

    companion object {
        const val TAG = "GatewayExecutor"
    }

    private val json = Json { ignoreUnknownKeys = true }

    private val mutex = Mutex()

    init {
        scope.launch {
            smsSender.activeSendsCount.collect { count: Int ->
                withContext(Dispatchers.Main) {
                    dispatch(GatewayMsg.QueueCountUpdated(count))
                }
            }
        }
        scope.launch {
            smsSender.recentActivity.collect { items ->
                withContext(Dispatchers.Main) {
                    dispatch(GatewayMsg.RecentActivityUpdated(items))
                }
            }
        }
    }

    override fun executeIntent(intent: GatewayStore.Intent) {
        when (intent) {
            GatewayStore.Intent.StartConnection -> startConnection()
            GatewayStore.Intent.StopConnection -> stopConnection()
        }
    }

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
                                    if (config.version.isNotEmpty()) storage.saveServerVersion(
                                        config.version
                                    )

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
                                        GatewayWsClient.SimInfo(
                                            it.slot,
                                            it.operator
                                        )
                                    },
                                    agentVersion = deviceInfo.getAppVersion(),
                                    androidVersion = deviceInfo.getAndroidVersion(),
                                )
                            )
                            delay(30_000)
                        }
                    } catch (e: CancellationException) {
                        throw e
                    } catch (_: Exception) {
                        // connection lost — wait before reconnecting
                    }

                    withContext(Dispatchers.Main) {
                        dispatch(GatewayMsg.ConnectionChanged(false))
                    }
                    delay(5_000)
                }
            }
            Log.d(TAG, "startConnection: end")
        }
    }

    private fun stopConnection() {
        dispatch(GatewayMsg.ConnectionRequestedChanged(false))
        scope.launch {
            wsClient.disconnect()
            withContext(Dispatchers.Main) {
                dispatch(GatewayMsg.ConnectionChanged(false))
            }
        }
    }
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
    }
}

fun StoreFactory.createGatewayStore(
    wsClient: GatewayWsClient,
    storage: AppStorage,
    deviceInfo: DeviceInfo,
    smsSender: SmsSender,
    smsRepository: SmsRepository,
): GatewayStore =
    object : GatewayStore, Store<GatewayStore.Intent, GatewayStore.State, Nothing> by create(
        name = "GatewayStore",
        initialState = GatewayStore.State(),
        executorFactory = {
            GatewayExecutor(
                wsClient,
                storage,
                deviceInfo,
                smsSender,
                smsRepository
            )
        },
        reducer = GatewayReducer,
    ) {}
