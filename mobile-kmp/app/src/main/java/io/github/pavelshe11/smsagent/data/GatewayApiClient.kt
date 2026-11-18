package io.github.pavelshe11.smsagent.data

import dev.zacsweers.metro.Inject
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.request.HttpRequestBuilder
import io.ktor.client.request.header
import io.ktor.client.request.post
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.URLBuilder
import io.ktor.http.isSuccess
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import java.io.IOException
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds

@Serializable
data class BindResponse(
    @SerialName("device_id") val deviceId: String,
    @SerialName("short_device_id") val shortDeviceId: String,
    @SerialName("device_token") val deviceToken: String,
    @SerialName("api_url") val apiUrl: String,
    @SerialName("user_id") val userId: String,
)

internal class BindHttpException(val statusCode: Int) : IOException()

/**
 * Сервер не признал device-токен: device-сессии больше нет.
 * Наследник IOException — иначе OkHttp не пропустит его через свой Callback.
 */
class UnauthorizedException : IOException("HTTP 401")

/** Сервер ответил 429: повторить не раньше, чем через [retryAfter]. */
class RateLimitedException(val retryAfter: Duration) : Exception("HTTP 429")

private fun HttpResponse.throwIfRateLimited() {
    if (status != HttpStatusCode.TooManyRequests) return
    throw RateLimitedException((headers[HttpHeaders.RetryAfter]?.toLongOrNull() ?: 1).seconds)
}

@Serializable
private data class ErrorResponse(val error: String? = null)

@Serializable
private data class BindRequest(
    val name: String,
    @SerialName("android_id") val androidId: String,
)

@Serializable
private data class SmsStatusItem(
    @SerialName("sms_id") val smsId: String,
    val status: String,
    val error: String? = null,
    @SerialName("sim_slot") val simSlot: Int? = null,
    @SerialName("status_at") val statusAt: String? = null,
)

@Serializable
private data class SmsStatusesRequest(val items: List<SmsStatusItem>)

@Serializable
private data class SmsStatusResult(@SerialName("sms_id") val smsId: String, val result: String)

@Serializable
private data class SmsStatusesResponse(val results: List<SmsStatusResult>)

@Serializable
private data class ReceiveSmsItem(
    val message: String,
    @SerialName("correspondent_phone_number") val correspondentPhoneNumber: String,
    val sim: GatewayWsClient.SimInfo? = null,
    @SerialName("status_at") val statusAt: String? = null,
)

@Serializable
private data class ReceiveSmsRequest(val items: List<ReceiveSmsItem>)

private fun Long.toStatusTime(): String =
    SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss.SSS'Z'", Locale.US).apply {
        timeZone = TimeZone.getTimeZone("UTC")
    }.format(Date(this))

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
        if (!response.status.isSuccess()) {
            val serverMessage = runCatching { response.body<ErrorResponse>().error }.getOrNull()
            if (serverMessage != null) throw IllegalStateException(serverMessage)
            throw BindHttpException(response.status.value)
        }
        response.body<BindResponse>()
    }

    suspend fun unbindDevice(deviceId: String, token: String, baseUrl: String): Result<Unit> = runCatching {
        val response = http.post { forAccount(baseUrl, token, "devices", deviceId, "unbind") }
        check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
    }

    /**
     * @return id SMS с известным подтверждённым исходом. conflict и
     * already_handed — как 409 у PATCH: сервер уже в более позднем состоянии.
     */
    suspend fun updateSmsStatuses(
        items: List<PendingSmsStatus>,
        token: String,
        baseUrl: String,
    ): Result<Set<String>> = runCatching {
        val response = http.post {
            forAccount(baseUrl, token, "sms", "statuses")
            setBody(SmsStatusesRequest(items.map { SmsStatusItem(it.smsId, it.status.value, it.error, it.simSlot, it.statusAt?.toStatusTime()) }))
        }
        response.throwIfRateLimited()
        check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
        response.body<SmsStatusesResponse>().results
            .filter { it.result in setOf("applied", "conflict", "already_handed") }
            .mapTo(mutableSetOf()) { it.smsId }
    }

    suspend fun sendSmsAll(
        items: List<PendingIncomingSms>,
        token: String,
        baseUrl: String,
    ): Result<Unit> = runCatching {
        val response = http.post {
            forAccount(baseUrl, token, "sms", "receive")
            setBody(ReceiveSmsRequest(items.map { ReceiveSmsItem(it.message, it.correspondentPhoneNumber, it.sim, it.statusAt?.toStatusTime()) }))
        }
        response.throwIfRateLimited()
        check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
    }
}
