package io.github.pavelshe11.mobile_kmp.data

import dev.zacsweers.metro.Inject
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.request.delete
import io.ktor.client.request.get
import io.ktor.client.request.header
import io.ktor.client.request.patch
import io.ktor.client.request.post
import io.ktor.client.request.setBody
import io.ktor.http.ContentType
import io.ktor.http.URLBuilder
import io.ktor.http.appendPathSegments
import io.ktor.http.contentType
import io.ktor.http.isSuccess
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class BindResponse(
    @SerialName("device_id")
    val deviceId: String,
    @SerialName("short_device_id")
    val shortDeviceId: String,
    @SerialName("device_token")
    val deviceToken: String,
    @SerialName("api_url")
    val apiUrl: String,
)

@Serializable
private data class ErrorResponse(val error: String? = null)

@Serializable
private data class SmsStatusRequest(
    val status: String,
    val error: String? = null,
    @SerialName("sim_slot") val simSlot: Int? = null,
)

@Serializable
private data class ReceiveSmsItem(
    val message: String,
    @SerialName("phone_number") val phoneNumber: String,
    @SerialName("sim_slot") val simSlot: Int? = null,
)

@Serializable
private data class ReceiveSmsRequest(
    val items: List<ReceiveSmsItem>,
)

@Inject
class GatewayApiClient(private val http: HttpClient) {

    suspend fun bind(connectUrl: String, deviceName: String): Result<BindResponse> = runCatching {
        val url = URLBuilder(connectUrl.trim()).apply {
            parameters.append("name", deviceName)
        }.buildString()
        val response = http.get(url)
        check(response.status.isSuccess()) {
            runCatching { response.body<ErrorResponse>().error }.getOrNull()
                ?: "HTTP ${response.status.value}"
        }
        response.body<BindResponse>()
    }

    suspend fun deleteDevice(
        apiUrl: String,
        deviceId: String,
        deviceToken: String
    ): Result<Unit> = runCatching {
        val url = URLBuilder(apiUrl).appendPathSegments("devices", deviceId).buildString()
        val response = http.delete(url) {
            header("X-Device-Token", deviceToken)
        }
        check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
    }

    suspend fun reportSmsStatus(
        apiUrl: String,
        deviceToken: String,
        smsId: String,
        status: String,
        error: String? = null,
        simSlot: Int? = null,
    ): Result<Unit> = runCatching {
        val url = URLBuilder(apiUrl).appendPathSegments("sms", smsId).buildString()
        val response = http.patch(url) {
            header("X-Device-Token", deviceToken)
            contentType(ContentType.Application.Json)
            setBody(SmsStatusRequest(status, error, simSlot))
        }
        check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
    }

    suspend fun receiveSmsAll(
        apiUrl: String,
        deviceToken: String,
        items: List<PendingIncomingSms>,
    ): Result<Unit> = runCatching {
        val url = URLBuilder(apiUrl).appendPathSegments("sms", "receive").buildString()
        val response = http.post(url) {
            header("X-Device-Token", deviceToken)
            contentType(ContentType.Application.Json)
            setBody(ReceiveSmsRequest(items.map { ReceiveSmsItem(it.message, it.phoneNumber, it.simSlot) }))
        }
        check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
    }
}
