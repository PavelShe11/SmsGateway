package io.github.pavelshe11.smsagent.data

import dev.zacsweers.metro.Inject
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.request.HttpRequestBuilder
import io.ktor.client.request.header
import io.ktor.client.request.patch
import io.ktor.client.request.post
import io.ktor.client.request.setBody
import io.ktor.http.HttpStatusCode
import io.ktor.http.URLBuilder
import io.ktor.http.isSuccess
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import java.io.IOException

@Serializable
data class BindResponse(
    @SerialName("device_id") val deviceId: String,
    @SerialName("short_device_id") val shortDeviceId: String,
    @SerialName("device_token") val deviceToken: String,
    @SerialName("api_url") val apiUrl: String,
    @SerialName("user_id") val userId: String,
)

/**
 * Сервер не признал device-токен: device-сессии больше нет.
 * Наследник IOException — иначе OkHttp не пропустит его через свой Callback.
 */
class UnauthorizedException : IOException("HTTP 401")

@Serializable
private data class ErrorResponse(val error: String? = null)

@Serializable
private data class BindRequest(
    val name: String,
    @SerialName("android_id") val androidId: String,
)

@Serializable
private data class SmsStatusRequest(
    val status: String,
    val error: String? = null,
    @SerialName("sim_slot") val simSlot: Int? = null,
)

@Serializable
private data class ReceiveSmsItem(
    val message: String,
    @SerialName("correspondent_phone_number") val correspondentPhoneNumber: String,
    val sim: GatewayWsClient.SimInfo? = null,
)

@Serializable
private data class ReceiveSmsRequest(val items: List<ReceiveSmsItem>)

@Inject
class GatewayApiClient(private val http: HttpClient) {

    private fun HttpRequestBuilder.forAccount(baseUrl: String, token: String, vararg segments: String) {
        val base = URLBuilder(baseUrl)
        url {
            protocol = base.protocol
            host = base.host
            port = base.port
            pathSegments = base.pathSegments.filter { it.isNotEmpty() } + segments
        }
        header("X-Device-Token", token)
    }

    suspend fun bindDevice(connectUrl: String, deviceName: String, androidId: String): Result<BindResponse> = runCatching {
        val response = http.post(connectUrl.trim()) {
            setBody(BindRequest(deviceName, androidId))
        }
        check(response.status.isSuccess()) {
            runCatching { response.body<ErrorResponse>().error }.getOrNull()
                ?: "HTTP ${response.status.value}"
        }
        response.body<BindResponse>()
    }

    suspend fun unbindDevice(deviceId: String, token: String, baseUrl: String): Result<Unit> = runCatching {
        val response = http.post { forAccount(baseUrl, token, "devices", deviceId, "unbind") }
        check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
    }

    suspend fun updateSmsStatus(
        smsId: String,
        status: SmsStatus,
        error: String? = null,
        simSlot: Int? = null,
        token: String,
        baseUrl: String,
    ): Result<Unit> = runCatching {
        val response = http.patch {
            forAccount(baseUrl, token, "sms", smsId)
            setBody(SmsStatusRequest(status.value, error, simSlot))
        }
        // 409 — сервер уже в более позднем состоянии по дереву переходов (entity.CanTransition),
        // досылать нечего. Ошибкой это не является, иначе запись никогда не подтвердится.
        if (response.status == HttpStatusCode.Conflict) return@runCatching
        check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
    }

    suspend fun sendSmsAll(
        items: List<PendingIncomingSms>,
        token: String,
        baseUrl: String,
    ): Result<Unit> = runCatching {
        val response = http.post {
            forAccount(baseUrl, token, "sms", "receive")
            setBody(ReceiveSmsRequest(items.map { ReceiveSmsItem(it.message, it.correspondentPhoneNumber, it.sim) }))
        }
        check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
    }
}
