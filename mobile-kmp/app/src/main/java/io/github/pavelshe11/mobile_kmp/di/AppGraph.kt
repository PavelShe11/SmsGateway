package io.github.pavelshe11.mobile_kmp.di

import android.content.Context
import com.arkivanov.mvikotlin.core.store.StoreFactory
import dev.zacsweers.metro.DependencyGraph
import dev.zacsweers.metro.Provides
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.mobile_kmp.BuildConfig
import io.github.pavelshe11.mobile_kmp.repository.AccountRepository
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.data.DeviceInfo
import io.github.pavelshe11.mobile_kmp.data.GatewayWsClient
import io.github.pavelshe11.mobile_kmp.data.SmsPermissionChecker
import io.github.pavelshe11.mobile_kmp.repository.SmsRepository
import io.github.pavelshe11.mobile_kmp.data.SystemInboxWriter
import io.github.pavelshe11.mobile_kmp.screens.root.RootComponent
import io.github.pavelshe11.mobile_kmp.store.GatewayStore
import io.github.pavelshe11.mobile_kmp.store.createGatewayStore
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
    val accountRepository: AccountRepository
    val smsRepository: SmsRepository
    val smsPermissionChecker: SmsPermissionChecker
    val systemInboxWriter: SystemInboxWriter
    val deviceInfo: DeviceInfo

    @Provides
    fun provideStoreFactory(): StoreFactory = createStoreFactory()

    @Provides
    fun provideHttpClient(): HttpClient = HttpClient(OkHttp) {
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
    }

    @SingleIn(AppGraph::class)
    @Provides
    fun provideGatewayStore(
        storeFactory: StoreFactory,
        wsClient: GatewayWsClient,
        appStorage: AppStorage,
        deviceInfo: DeviceInfo,
        smsRepository: SmsRepository,
        accountRepository: AccountRepository,
        smsPermissionChecker: SmsPermissionChecker,
    ): GatewayStore = storeFactory.createGatewayStore(
        wsClient, appStorage, deviceInfo, smsRepository, accountRepository, smsPermissionChecker
    )

    @DependencyGraph.Factory
    fun interface Factory {
        fun create(@Provides context: Context): AppGraph
    }
}
