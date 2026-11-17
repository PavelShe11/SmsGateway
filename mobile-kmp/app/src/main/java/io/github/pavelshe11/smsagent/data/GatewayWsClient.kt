package io.github.pavelshe11.smsagent.data

import android.util.Log
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.smsagent.di.AppGraph
import io.ktor.client.HttpClient
import io.ktor.client.plugins.websocket.DefaultClientWebSocketSession
import io.ktor.client.plugins.websocket.webSocketSession
import io.ktor.client.request.header
import io.ktor.client.request.url
import io.ktor.http.URLProtocol
import io.ktor.http.appendPathSegments
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.cancelChildren
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.job
import kotlinx.coroutines.withContext
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import io.ktor.websocket.Frame
import kotlinx.serialization.encodeToString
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

    private val json = Json { ignoreUnknownKeys = true }

    private companion object {
        const val TAG = "WsClient"
    }

    val status: StateFlow<Status> get() = _status.asStateFlow()
    private val _status = MutableStateFlow(Status.DISABLE)
    private val _ready = MutableStateFlow(false)
    val ready: StateFlow<Boolean> get() = _ready.asStateFlow()

    private val coroutineScope = CoroutineScope(SupervisorJob())

    private var session: DefaultClientWebSocketSession? = null
    private var sessionJob: Job? = null
    private var generation = 0L
    private val connectMutex = Mutex()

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
        data object Ready : Command { override val event = "device:ready" }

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
        synchronizeBeforeReady: suspend () -> Unit,
        isCurrentAccount: suspend () -> Boolean,
        userId: String,
    ) = connectMutex.withLock {
        if (!isCurrentAccount()) return@withLock
        disconnect()
        val expectedGeneration = mutex.withLock { generation }
        val opened = http.webSocketSession {
            url(apiUrl)
            url {
                protocol = if (protocol == URLProtocol.HTTPS) URLProtocol.WSS else URLProtocol.WS
                appendPathSegments("ws", encodeSlash = true)
            }
            header("X-Device-Token", token)
        }
        if (!isCurrentAccount()) {
            opened.cancel()
            return@withLock
        }
        mutex.withLock {
            if (generation != expectedGeneration) {
                opened.cancel()
                return@withLock
            }
            _ready.value = false
            session = opened
            val job = coroutineScope.launch(start = CoroutineStart.LAZY) {
                runSession(opened, synchronizeBeforeReady, isCurrentAccount, userId)
            }
            sessionJob = job
            _status.value = Status.CONNECTED
            job.start()
        }
        Unit
    }

    internal suspend fun runSession(
        opened: DefaultClientWebSocketSession,
        synchronizeBeforeReady: suspend () -> Unit,
        isCurrentAccount: suspend () -> Boolean = { true },
        userId: String,
    ) {
        val router = handler.buildRouter(userId)
        try {
            coroutineScope {
                launch { runHeartbeat(opened) }
                launch {
                    try {
                        synchronizeBeforeReady()
                    } catch (ex: CancellationException) {
                        currentCoroutineContext().ensureActive()
                        throw IllegalStateException("Readiness synchronization cancelled", ex)
                    }
                    currentCoroutineContext().ensureActive()
                    check(isCurrentAccount()) { "Account changed" }
                    sendTo(opened, Command.Ready)
                    mutex.withLock { if (session === opened) _ready.value = true }
                }
                try {
                    for (frame in opened.incoming) {
                        currentCoroutineContext().ensureActive()
                        if (frame !is Frame.Text) continue
                        if (!isCurrentAccount()) throw CancellationException("Account changed")
                        try {
                            router.route(json.decodeFromString<IncomingWsMessage>(String(frame.data, Charsets.UTF_8)), this@GatewayWsClient)
                        } catch (ex: CancellationException) {
                            throw ex
                        } catch (ex: Exception) {
                            Log.w(TAG, "Failed to handle WS message", ex)
                        }
                    }
                } finally {
                    coroutineContext.cancelChildren()
                }
            }
        } catch (ex: CancellationException) {
            throw ex
        } catch (ex: Exception) {
            Log.e(TAG, "WS closed: ${ex.message}", ex)
        } finally {
            opened.cancel()
            withContext(NonCancellable) {
                mutex.withLock {
                    if (session === opened) {
                        session = null
                        sessionJob = null
                        _ready.value = false
                        _status.value = Status.DISABLE
                    }
                }
            }
        }
    }

    suspend fun disconnect() {
        val (opened, job) = mutex.withLock {
            val previous = session to sessionJob
            generation++
            _ready.value = false
            _status.value = Status.DISABLE
            previous
        }
        // A reconnect command is handled inside this job; never join ourselves.
        val caller = currentCoroutineContext().job
        val ownSession = job?.contains(caller) == true
        opened?.cancel()
        job?.cancel()
        if (job != null && !ownSession) job.join()
    }

    private fun Job.contains(other: Job): Boolean = this === other || children.any { it.contains(other) }

    suspend fun send(command: Command) {
        val opened = mutex.withLock { session } ?: return
        sendTo(opened, command)
    }

    private suspend fun sendTo(opened: DefaultClientWebSocketSession, command: Command) {
        val payload = when (command) {
            Command.Ready -> json.encodeToString(WsMessage("device:ready", emptyMap<String, String>()))
            is Command.Heartbeat -> json.encodeToString(WsMessage(command.event, command))
        }
        opened.send(Frame.Text(payload))
    }

    private suspend fun runHeartbeat(opened: DefaultClientWebSocketSession) {
        while (currentCoroutineContext().isActive) {
            sendTo(opened,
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
