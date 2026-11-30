package io.github.pavelshe11.smsagent.data

import android.util.Log
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.JsonElement

@Serializable
data class SendSmsTask(
    @SerialName("sms_id") val smsId: String,
    val message: String,
    @SerialName("correspondent_phone_number") val correspondentPhoneNumber: String,
    @SerialName("to_sim") val toSim: Int,
    @SerialName("sim_id") val simId: String? = null,
)

@Serializable
internal data class IncomingWsMessage(
    val event: String,
    val data: JsonElement,
)

class WsRouter {
    private val handlers = mutableMapOf<String, suspend (JsonElement, GatewayWsClient) -> Unit>()

    fun on(event: String, handler: suspend (JsonElement, GatewayWsClient) -> Unit): WsRouter {
        handlers[event] = handler
        return this
    }

    internal suspend fun route(message: IncomingWsMessage, client: GatewayWsClient) {
        val handler = handlers[message.event]
        if (handler != null) handler(message.data, client)
        else Log.w(TAG, "Unknown WS event: ${message.event}")
    }

    companion object {
        private const val TAG = "WsRouter"
    }
}

@Serializable
data class ServerConfig(
    @SerialName("panel_url") val panelUrl: String = "",
    val version: String = "",
    val name: String = "",
    @SerialName("queue_capacity") val queueCapacity: Int = 0,
)

@Serializable
data class DeviceState(
    @SerialName("is_active") val isActive: Boolean,
)
