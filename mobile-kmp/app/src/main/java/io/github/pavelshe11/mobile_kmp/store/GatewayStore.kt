package io.github.pavelshe11.mobile_kmp.store

import android.content.Context
import android.os.BatteryManager
import android.telephony.SubscriptionManager
import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.data.DeviceInfo
import io.github.pavelshe11.mobile_kmp.data.GatewayWsClient
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

interface GatewayStore : Store<GatewayStore.Intent, GatewayStore.State, Nothing> {

    sealed interface Intent {
        data object StartSync : Intent
        data object StopSync : Intent
    }

    data class State(val isSyncing: Boolean = false)
}

private sealed interface GatewayMsg {
    data class StatusSyncChanged(val isSyncing: Boolean) : GatewayMsg
}

private class GatewayExecutor(
    private val wsClient: GatewayWsClient,
    private val storage: AppStorage,
    private val deviceInfo: DeviceInfo,
) : CoroutineExecutor<GatewayStore.Intent, Nothing, GatewayStore.State, GatewayMsg, Nothing>() {

    private var connectionJob: Job? = null

    override fun executeIntent(intent: GatewayStore.Intent) {
        when (intent) {
            GatewayStore.Intent.StartSync -> startSync()
            GatewayStore.Intent.StopSync -> stopSync()
        }
    }

    private fun startSync() {
        if (connectionJob?.isActive == true) return
        connectionJob = scope.launch {
            while (true) {
                val token = storage.deviceToken.first()
                val apiUrl = storage.serverUrl.first()
                if (token == null || apiUrl == null) {
                    delay(5_000)
                    continue
                }

                dispatch(GatewayMsg.StatusSyncChanged(false))
                try {
                    launch {
                        wsClient.connect(apiUrl, token, onConnected = {
                            withContext(Dispatchers.Main) {
                                dispatch(GatewayMsg.StatusSyncChanged(true))
                            }
                        })
                    }
                    while (true) {
                        wsClient.sendHeartbeat(
                            battery = deviceInfo.getBatteryLevel(),
                            isCharging = deviceInfo.isCharging(),
                            simList = deviceInfo.getSimList().map {
                                GatewayWsClient.SimInfo(
                                    it.slot,
                                    it.operator
                                )
                            },
                        )
                        delay(1_000)
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (_: Exception) {
                    // connection lost — wait before reconnecting
                }

                withContext(Dispatchers.Main) {
                    dispatch(GatewayMsg.StatusSyncChanged(false))
                }
                delay(5_000)
            }
        }
    }

    private fun stopSync() {
        connectionJob?.cancel()
        connectionJob = null
        dispatch(GatewayMsg.StatusSyncChanged(false))
    }
}

private object GatewayReducer : Reducer<GatewayStore.State, GatewayMsg> {
    override fun GatewayStore.State.reduce(msg: GatewayMsg): GatewayStore.State = when (msg) {
        is GatewayMsg.StatusSyncChanged -> copy(isSyncing = msg.isSyncing)
    }
}

fun StoreFactory.createGatewayStore(
    wsClient: GatewayWsClient,
    storage: AppStorage,
    deviceInfo: DeviceInfo
): GatewayStore =
    object : GatewayStore, Store<GatewayStore.Intent, GatewayStore.State, Nothing> by create(
        name = "GatewayStore",
        initialState = GatewayStore.State(),
        executorFactory = { GatewayExecutor(wsClient, storage, deviceInfo) },
        reducer = GatewayReducer,
    ) {}
