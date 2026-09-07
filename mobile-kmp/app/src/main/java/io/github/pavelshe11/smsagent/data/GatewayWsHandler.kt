package io.github.pavelshe11.smsagent.data

import dev.zacsweers.metro.Inject
import io.github.pavelshe11.smsagent.repository.AccountRepository
import kotlinx.coroutines.flow.first
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.decodeFromJsonElement

@Inject
class GatewayWsHandler(
    private val smsSender: SmsSender,
    private val accountRepository: AccountRepository,
    private val appStorage: AppStorage,
) {
    private val json = Json { ignoreUnknownKeys = true }

    fun buildRouter(): WsRouter = WsRouter()
        .on("task:send_sms", ::sendSms)
        .on("server:config", ::config)
        .on("server:device_state", ::deviceState)
        .on("command:reconnect") { _, client -> client.disconnect() }

    private suspend fun sendSms(data: JsonElement, client: GatewayWsClient) {
        val task = json.decodeFromJsonElement<SendSmsTask>(data)
        val userId = appStorage.activeUserId.first() ?: return
        smsSender.send(task, userId)
    }

    private suspend fun config(data: JsonElement, client: GatewayWsClient) {
        val config = json.decodeFromJsonElement<ServerConfig>(data)
        accountRepository.updateActive {
            it.copy(
                panelUrl = config.panelUrl,
                deviceName = config.name.ifBlank { it.deviceName },
                queueCapacity = if (config.queueCapacity > 0) config.queueCapacity else it.queueCapacity,
            )
        }
    }

    private suspend fun deviceState(data: JsonElement, client: GatewayWsClient) {
        val state = json.decodeFromJsonElement<DeviceState>(data)
        accountRepository.updateActive { it.copy(isSendingEnabled = state.isActive) }
    }
}
