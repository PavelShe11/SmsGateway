package io.github.pavelshe11.mobile_kmp.data

import dev.zacsweers.metro.Inject
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.request.delete
import io.ktor.client.request.patch
import io.ktor.client.request.post
import io.ktor.client.request.setBody
import io.ktor.http.appendPathSegments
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
private data class BindRequest(
    val name: String,
    @SerialName("android_id")
    val androidId: String,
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
    @SerialName("phone_number") val phoneNumber: String,
    @SerialName("sim_slot") val simSlot: Int? = null,
)

@Serializable
private data class ReceiveSmsRequest(
    val items: List<ReceiveSmsItem>,
)

@Inject
class GatewayApiClient(private val http: HttpClient) {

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

    suspend fun unboundDevice(deviceId: String): Result<Unit> = runCatching {
        val response = http.delete {
            url { appendPathSegments("devices", deviceId) }
        }
        check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
    }

    suspend fun updateSmsStatus(
        smsId: String,
        status: SmsStatus,
        error: String? = null,
        simSlot: Int? = null,
    ): Result<Unit> = runCatching {
        val response = http.patch {
            url { appendPathSegments("sms", smsId) }
            setBody(SmsStatusRequest(status.value, error, simSlot))
        }
        check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
    }

    suspend fun sendSmsAll(
        items: List<PendingIncomingSms>,
    ): Result<Unit> = runCatching {
        val response = http.post {
            url { appendPathSegments("sms", "receive") }
            setBody(ReceiveSmsRequest(items.map { ReceiveSmsItem(it.message, it.phoneNumber, it.simSlot) }))
        }
        check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
    }
}
