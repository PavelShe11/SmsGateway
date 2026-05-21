package io.github.pavelshe11.mobile_kmp.data

import android.util.Log
import dev.zacsweers.metro.Inject
import io.ktor.client.HttpClient
import io.ktor.client.plugins.websocket.DefaultClientWebSocketSession
import io.ktor.client.plugins.websocket.sendSerialized
import io.ktor.client.plugins.websocket.webSocket
import io.ktor.client.request.header
import io.ktor.http.URLBuilder
import io.ktor.http.URLProtocol
import io.ktor.http.appendPathSegments
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Inject
class GatewayWsClient(private val http: HttpClient) {

    private companion object {
        const val TAG = "WsClient"
    }

    private var connectionJob: Job? = null
    private val coroutineScope = CoroutineScope(Dispatchers.Default + SupervisorJob())
    private val mutex = Mutex()

    @Serializable
    data class SimInfo(
        val slot: Int,
        val operator: String,
    )

    @Serializable
    private data class HeartbeatData(
        val battery: Int,
        @SerialName("is_charging") val isCharging: Boolean,
        @SerialName("sim_list") val simList: List<SimInfo>,
    )

    @Serializable
    private data class WsMessage<T>(
        val event: String,
        val data: T,
    )

    private sealed interface Command {
        data class Heartbeat(
            val battery: Int,
            val isCharging: Boolean,
            val simList: List<SimInfo>,
        ) : Command
    }

    private val commands = Channel<Command>(Channel.CONFLATED)

    suspend fun connect(
        apiUrl: String,
        token: String,
        onConnected: suspend () -> Unit = {},
    ) {
        val alreadyConnected = mutex.withLock {
            if (connectionJob?.isActive == true) {
                true
            } else {
                connectionJob = coroutineScope.launch {
                    val wsUrl = URLBuilder(apiUrl).apply {
                        protocol = if (protocol == URLProtocol.HTTPS) URLProtocol.WSS else URLProtocol.WS
                        appendPathSegments("ws", encodeSlash = true)
                    }.buildString()
                    http.webSocket(wsUrl, {
                        header("X-Device-Token", token)
                    }) {
                        onConnected()
                        launch {
                            for (frame in incoming) {
                                Log.d(TAG, "← $frame")
                            }
                        }
                        for (command in commands) {
                            when (command) {
                                is Command.Heartbeat -> sendHeartbeatFrame(
                                    command.battery,
                                    command.isCharging,
                                    command.simList,
                                )
                            }
                        }
                    }
                }
                false
            }
        }
        if (alreadyConnected) onConnected()
    }

    suspend fun disconnect() {
        mutex.withLock {
            connectionJob?.cancel()
            connectionJob = null
        }
    }

    fun sendHeartbeat(battery: Int, isCharging: Boolean, simList: List<SimInfo>) {
        coroutineScope.launch {
            commands.send(Command.Heartbeat(battery, isCharging, simList))
        }
    }

    private suspend fun DefaultClientWebSocketSession.sendHeartbeatFrame(
        battery: Int,
        isCharging: Boolean,
        simList: List<SimInfo>,
    ) {
        val message = WsMessage(
            event = "device:heartbeat",
            data = HeartbeatData(
                battery = battery,
                isCharging = isCharging,
                simList = simList.map { (slot, operator) -> SimInfo(slot, operator) },
            ),
        )
        Log.d(TAG, "→ $message")
        sendSerialized(message)
    }
}
