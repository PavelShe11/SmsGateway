package io.github.pavelshe11.mobile_kmp.data

import dev.zacsweers.metro.Inject
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.decodeFromJsonElement

@Inject
class GatewayWsHandler(
    private val smsSender: SmsSender,
    private val storage: AppStorage,
) {
    private val json = Json { ignoreUnknownKeys = true }

    fun buildRouter(): WsRouter = WsRouter()
        .on("task:send_sms", ::sendSms)
        .on("server:config", ::config)
        .on("server:device_state", ::deviceState)
        .on("command:restart") { _, client ->
            client.disconnect()
        }

    private fun sendSms(data: JsonElement, client: GatewayWsClient) {
        val task = json.decodeFromJsonElement<SendSmsTask>(data)
        smsSender.send(task)
    }

    private suspend fun config(data: JsonElement, client: GatewayWsClient) {
        val config = json.decodeFromJsonElement<ServerConfig>(data)
        storage.savePanelUrl(config.panelUrl)
        if (config.queueCapacity > 0) storage.saveQueueCapacity(config.queueCapacity)
        if (config.sendDelayMs > 0) storage.saveSendDelayMs(config.sendDelayMs)
    }

    private suspend fun deviceState(data: JsonElement, client: GatewayWsClient) {
        val state = json.decodeFromJsonElement<DeviceState>(data)
        storage.saveSendingEnabled(state.isActive)
    }

}
