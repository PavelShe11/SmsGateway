package io.github.pavelshe11.smsagent.data

import android.util.Log
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.smsagent.di.AppGraph
import io.ktor.client.HttpClient
import io.ktor.client.plugins.websocket.DefaultClientWebSocketSession
import io.ktor.client.plugins.websocket.sendSerialized
import io.ktor.client.plugins.websocket.webSocket
import io.ktor.client.plugins.websocket.webSocketSession
import io.ktor.client.request.header
import io.ktor.client.request.url
import io.ktor.http.URLBuilder
import io.ktor.http.URLProtocol
import io.ktor.http.appendPathSegments
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import io.ktor.websocket.Frame
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlin.time.Duration.Companion.milliseconds

// WHY singleton: клиента просят из двух мест — цикл в сервисе и стор. Без @SingleIn каждый
// получил бы свой экземпляр: сервис подключал бы один, а стор смотрел бы на status другого.
@Inject
@SingleIn(AppGraph::class)
class GatewayWsClient (
    private val http: HttpClient,
    private val handler: GatewayWsHandler,
    private val deviceInfo: DeviceInfo,
) {

    val router: WsRouter = handler.buildRouter()

    private val json = Json { ignoreUnknownKeys = true }

    private companion object {
        const val TAG = "WsClient"
    }

    val status: StateFlow<Status> get() = _status.asStateFlow()
    private val _status = MutableStateFlow(Status.DISABLE)

    private val coroutineScope = CoroutineScope(SupervisorJob())

    private var session: DefaultClientWebSocketSession? = null

    private val mutex = Mutex()

    enum class Status {
        CONNECTED, DISABLE
    }


    @Serializable
    data class SimInfo(
        val slot: Int,
        val operator: String,
        @SerialName("carrier_id")
        val carrierId: Int?,
        @SerialName("phone_number")
        val phoneNumber: String,
    )

    @Serializable
    data class WsMessage<T>(
        val event: String,
        val data: T,
    )

    @Serializable
    sealed interface Command {
        val event: String

        val wsMessage: WsMessage<Command> get() = WsMessage(event, this)

        @Serializable
        data class Heartbeat(
            val battery: Int,
            @SerialName("is_charging")
            val isCharging: Boolean,
            @SerialName("sim_list")
            val simList: List<SimInfo>,
            @SerialName("agent_version")
            val agentVersion: String,
            @SerialName("android_version")
            val androidVersion: String,
        ) : Command {
            override val event: String = "device:heartbeat"
        }
    }

    suspend fun connect(
        apiUrl: String,
        token: String,
    ) {
        mutex.withLock {
            if (session?.isActive == true) {
                return
            }

            session = http.webSocketSession {
                url(apiUrl)
                url {
                    protocol = if (protocol == URLProtocol.HTTPS) URLProtocol.WSS else URLProtocol.WS
                    appendPathSegments("ws", encodeSlash = true)
                }
                header("X-Device-Token", token)
            }.apply {
                coroutineScope.launch {
                    try {
                        for (frame in incoming) {
                            Log.d(TAG, "<- $frame")
                            if (frame !is Frame.Text) continue
                            val text = String(frame.data, Charsets.UTF_8)
                            runCatching {
                                val msg = json.decodeFromString<IncomingWsMessage>(text)
                                router.route(msg, this@GatewayWsClient)
                            }.onFailure { Log.w(TAG, "Failed to parse WS message: $text", it) }
                        }
                    } catch (ex: CancellationException) {
                        throw ex
                    } catch (ex: Exception) {
                        Log.e(TAG, "WS closed: ${ex.message}", ex)
                    } finally {
                        mutex.withLock {
                            session = null
                            _status.update { Status.DISABLE }
                        }
                    }
                }
            }
            _status.update { Status.CONNECTED }
            coroutineScope.launch { runHeartbeat() }
            Log.d(TAG, "new ws session")
        }
    }

    suspend fun disconnect() {
        mutex.withLock {
            if (_status.value == Status.DISABLE) {
                return@withLock
            }
            session?.cancel()
            session = null
            _status.update { Status.DISABLE }
        }
    }

    suspend fun send(command: Command) {
        Log.d(TAG, "-> ${command.wsMessage}")
        session?.sendSerialized(command.wsMessage)
    }

    private suspend fun runHeartbeat() {
        while (status.value == Status.CONNECTED) {
            send(
                Command.Heartbeat(
                    battery = deviceInfo.getBatteryLevel(),
                    isCharging = deviceInfo.isCharging(),
                    simList = deviceInfo.getSimList().map {
                        SimInfo(it.slot, it.operator, it.carrierId, it.phoneNumber)
                    },
                    agentVersion = deviceInfo.getAppVersion(),
                    androidVersion = deviceInfo.getAndroidVersion(),
                )
            )
            delay(30_000.milliseconds)
        }
    }
}
