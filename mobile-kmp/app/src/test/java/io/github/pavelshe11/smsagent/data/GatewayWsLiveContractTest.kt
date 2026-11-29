package io.github.pavelshe11.smsagent.data

import io.ktor.client.HttpClient
import io.ktor.client.engine.okhttp.OkHttp
import io.ktor.client.plugins.websocket.WebSockets
import io.ktor.client.request.*
import io.ktor.client.statement.bodyAsText
import io.ktor.http.*
import io.mockk.every
import io.mockk.mockk
import kotlinx.coroutines.*
import kotlinx.coroutines.channels.Channel
import kotlinx.serialization.json.*
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test
import java.util.UUID

class GatewayWsLiveContractTest {
    @Test fun dispatchWaitsForSynchronizationAcrossReconnect() {
        val base = System.getenv("CONTRACT_API_URL")
        assumeTrue("Requires a disposable contract backend", base != null)
        val key = requireNotNull(System.getenv("CONTRACT_API_KEY"))
        val device = requireNotNull(System.getenv("CONTRACT_DEVICE_ID"))
        val token = requireNotNull(System.getenv("CONTRACT_DEVICE_TOKEN"))
        val json = Json { ignoreUnknownKeys = true }
        val tasks = Channel<SendSmsTask>(Channel.UNLIMITED)
        val heartbeatBattery = 73
        val handler = mockk<GatewayWsHandler>()
        every { handler.buildRouter(any()) } returns WsRouter().on("task:send_sms") { data, _ ->
            tasks.send(json.decodeFromJsonElement<SendSmsTask>(data))
        }
        val info = mockk<DeviceInfo>(relaxed = true)
        every { info.getBatteryLevel() } returns heartbeatBattery
        every { info.getSimList() } returns listOf(DeviceInfo.SimInfo(0, "contract", null, "+12025550111"))
        val http = HttpClient(OkHttp) { install(WebSockets) }
        val client = GatewayWsClient(http, handler, info)
        val api = base!!.trimEnd('/')
        runBlocking {
            suspend fun get(path: String): JsonObject {
                val response = http.get(api + path) { header("X-Api-Key", key) }
                assertEquals(200, response.status.value)
                return json.parseToJsonElement(response.bodyAsText()).jsonObject
            }
            suspend fun connect(gate: CompletableDeferred<Unit>) {
                client.connect(api, token, { gate.await() }, { true }, "contract")
                withTimeout(15000) {
                    while (true) {
                        val state = get("/devices/$device")
                        if (state["is_online"]?.jsonPrimitive?.boolean == true &&
                            state["status"]?.jsonPrimitive?.content == "syncing" &&
                            state["battery"]?.jsonPrimitive?.int == heartbeatBattery
                        ) break
                        delay(100)
                    }
                }
            }
            var id: String? = null
            try {
                connect(CompletableDeferred())
                val message = "contract-" + UUID.randomUUID()
                val response = http.post("$api/sms/send") {
                    header("X-Api-Key", key)
                    contentType(ContentType.Application.Json)
                    setBody(buildJsonObject {
                        put("requested_device_id", device)
                        put("correspondent_phone_number", "+12025550100")
                        put("message", message)
                    }.toString())
                }
                assertEquals(201, response.status.value)
                id = json.parseToJsonElement(response.bodyAsText()).jsonObject.getValue("id").jsonPrimitive.content
                client.disconnect()
                val gate = CompletableDeferred<Unit>()
                connect(gate)
                val status = get("/sms/$id").getValue("status").jsonPrimitive.content
                observeLive("agent.ws.new-session", "Check dispatch barrier before readiness after reconnect",
                    "pending, empty=true", "$status, empty=${tasks.tryReceive().isFailure}")
                gate.complete(Unit)
                val task = withTimeout(30000) { tasks.receive() }
                observeLive("agent.ws.task", "Decode dispatched SMS after readiness",
                    "$id $message +12025550100", "${task.smsId} ${task.message} ${task.correspondentPhoneNumber}")
            } finally {
                try {
                    client.disconnect()
                    if (id != null) http.delete("$api/sms/$id") { header("X-Api-Key", key) }
                } finally {
                    http.close()
                }
            }
        }
    }
}
