package io.github.pavelshe11.mobile_kmp.data

import dev.zacsweers.metro.Inject
import io.ktor.client.HttpClient
import io.ktor.client.request.delete
import io.ktor.client.request.header
import io.ktor.http.URLBuilder
import io.ktor.http.appendPathSegments
import io.ktor.http.isSuccess

@Inject
class GatewayApiClient(private val http: HttpClient) {

    suspend fun deleteDevice(apiUrl: String, deviceId: String, deviceToken: String): Result<Unit> =
        runCatching {
            val url = URLBuilder(apiUrl).appendPathSegments("devices", deviceId).buildString()
            val response = http.delete(url) {
                header("X-Device-Token", deviceToken)
            }
            check(response.status.isSuccess()) { "HTTP ${response.status.value}" }
        }
}
