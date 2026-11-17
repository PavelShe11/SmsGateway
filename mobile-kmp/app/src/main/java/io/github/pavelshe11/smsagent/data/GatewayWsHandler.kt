package io.github.pavelshe11.smsagent.data

import dev.zacsweers.metro.Inject
import io.github.pavelshe11.smsagent.repository.AccountRepository
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.decodeFromJsonElement

@Inject
class GatewayWsHandler(
    private val smsSender: SmsSender,
    private val accountRepository: AccountRepository,
) {
    private val json = Json { ignoreUnknownKeys = true }

    fun buildRouter(userId: String): WsRouter = WsRouter()
        .on("task:send_sms") { data, _ -> sendSms(data, userId) }
        .on("server:config") { data, _ -> config(data, userId) }
        .on("server:device_state") { data, _ -> deviceState(data, userId) }
        .on("command:reconnect") { _, client -> client.disconnect() }

    private suspend fun sendSms(data: JsonElement, userId: String) {
        val task = json.decodeFromJsonElement<SendSmsTask>(data)
        smsSender.send(task, userId)
    }

    private suspend fun config(data: JsonElement, userId: String) {
        val config = json.decodeFromJsonElement<ServerConfig>(data)
        accountRepository.updateForAccount(userId) {
            it.copy(
                panelUrl = config.panelUrl,
                deviceName = config.name.ifBlank { it.deviceName },
                queueCapacity = if (config.queueCapacity > 0) config.queueCapacity else it.queueCapacity,
            )
        }
    }

    private suspend fun deviceState(data: JsonElement, userId: String) {
        val state = json.decodeFromJsonElement<DeviceState>(data)
        accountRepository.updateForAccount(userId) { it.copy(isSendingEnabled = state.isActive) }
    }
}
