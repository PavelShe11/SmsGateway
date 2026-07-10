package io.github.pavelshe11.mobile_kmp.data

import io.ktor.client.plugins.api.*
import io.ktor.http.URLBuilder
import kotlinx.coroutines.flow.first

class DeviceAuthConfig {
    lateinit var storage: AppStorage
}

val DeviceAuthPlugin = createClientPlugin("DeviceAuthPlugin", ::DeviceAuthConfig) {
    val storage = pluginConfig.storage
    onRequest { request, _ ->
        if (request.headers.contains("X-Device-Token")) return@onRequest
        val baseUrl = storage.serverUrl.first() ?: return@onRequest
        val token = storage.deviceToken.first() ?: return@onRequest
        request.headers.append("X-Device-Token", token)
        if (request.url.host.isEmpty()) {
            val currentSegments = request.url.pathSegments.filter { it.isNotEmpty() }
            val base = URLBuilder(baseUrl)
            request.url.protocol = base.protocol
            request.url.host = base.host
            request.url.port = base.port
            request.url.pathSegments = base.pathSegments.filter { it.isNotEmpty() } + currentSegments
        }
    }
}
