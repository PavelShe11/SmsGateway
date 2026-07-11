package io.github.pavelshe11.mobile_kmp.di

import android.content.Context
import com.arkivanov.mvikotlin.core.store.StoreFactory
import dev.zacsweers.metro.DependencyGraph
import dev.zacsweers.metro.Provides
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.mobile_kmp.BuildConfig
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.data.DeviceAuthPlugin
import io.github.pavelshe11.mobile_kmp.data.DeviceInfo
import io.github.pavelshe11.mobile_kmp.data.GatewayApiClient
import io.github.pavelshe11.mobile_kmp.data.GatewayWsClient
import io.github.pavelshe11.mobile_kmp.data.SmsPermissionChecker
import io.github.pavelshe11.mobile_kmp.data.SmsQueue
import io.github.pavelshe11.mobile_kmp.data.SmsRepository
import io.github.pavelshe11.mobile_kmp.data.SystemInboxWriter
import io.github.pavelshe11.mobile_kmp.screens.root.RootComponent
import io.github.pavelshe11.mobile_kmp.store.GatewayStore
import io.github.pavelshe11.mobile_kmp.store.createGatewayStore
import java.io.File
import io.ktor.client.*
import io.ktor.client.engine.okhttp.*
import io.ktor.client.plugins.contentnegotiation.*
import io.ktor.client.plugins.defaultRequest
import io.ktor.client.plugins.logging.*
import io.ktor.client.plugins.websocket.WebSockets
import io.ktor.http.ContentType
import io.ktor.http.contentType
import io.ktor.serialization.kotlinx.KotlinxWebsocketSerializationConverter
import io.ktor.serialization.kotlinx.json.*
import kotlinx.serialization.json.Json

@SingleIn(AppGraph::class)
@DependencyGraph
interface AppGraph {

    val rootComponentFactory: RootComponent.Factory
    val storage: AppStorage
    val gatewayStore: GatewayStore
    val smsRepository: SmsRepository
    val smsPermissionChecker: SmsPermissionChecker

    @Provides
    fun provideStoreFactory(): StoreFactory = createStoreFactory()

    @Provides
    fun provideHttpClient(storage: AppStorage): HttpClient = HttpClient(OkHttp) {
        if (BuildConfig.DEBUG) {
            install(Logging) {
                logger = Logger.DEFAULT
                level = LogLevel.ALL
            }
        }
        install(WebSockets) {
            pingInterval = 20_000
            contentConverter = KotlinxWebsocketSerializationConverter(Json { ignoreUnknownKeys = true })
        }
        install(ContentNegotiation) {
            json(Json { ignoreUnknownKeys = true })
        }
        defaultRequest {
            contentType(ContentType.Application.Json)
        }
        install(DeviceAuthPlugin) {
            this.storage = storage
        }
    }

    @SingleIn(AppGraph::class)
    @Provides
    fun provideSmsQueue(context: Context): SmsQueue =
        SmsQueue(File(context.filesDir, "sms_queue.json"))

    @SingleIn(AppGraph::class)
    @Provides
    fun provideGatewayStore(
        storeFactory: StoreFactory,
        wsClient: GatewayWsClient,
        storage: AppStorage,
        deviceInfo: DeviceInfo,
        smsRepository: SmsRepository,
        apiClient: GatewayApiClient,
        smsPermissionChecker: SmsPermissionChecker,
    ): GatewayStore = storeFactory.createGatewayStore(wsClient, storage, deviceInfo, smsRepository, apiClient, smsPermissionChecker)

    @DependencyGraph.Factory
    fun interface Factory {
        fun create(@Provides context: Context): AppGraph
    }
}
