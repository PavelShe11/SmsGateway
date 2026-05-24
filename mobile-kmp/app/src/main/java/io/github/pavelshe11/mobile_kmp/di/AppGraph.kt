package io.github.pavelshe11.mobile_kmp.di

import android.content.Context
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.logging.store.LoggingStoreFactory
import com.arkivanov.mvikotlin.main.store.DefaultStoreFactory
import dev.zacsweers.metro.DependencyGraph
import dev.zacsweers.metro.Provides
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.mobile_kmp.BuildConfig
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.data.DeviceInfo
import io.github.pavelshe11.mobile_kmp.data.GatewayApiClient
import io.github.pavelshe11.mobile_kmp.data.GatewayWsClient
import io.github.pavelshe11.mobile_kmp.data.SmsSender
import io.github.pavelshe11.mobile_kmp.data.SmsQueue
import io.github.pavelshe11.mobile_kmp.data.SmsRepository
import io.github.pavelshe11.mobile_kmp.decompose.RootComponent
import io.github.pavelshe11.mobile_kmp.store.GatewayStore
import io.github.pavelshe11.mobile_kmp.store.createGatewayStore
import java.io.File
import io.ktor.client.*
import io.ktor.client.engine.okhttp.*
import io.ktor.client.plugins.contentnegotiation.*
import io.ktor.client.plugins.logging.*
import io.ktor.client.plugins.websocket.WebSockets
import io.ktor.serialization.kotlinx.KotlinxWebsocketSerializationConverter
import io.ktor.serialization.kotlinx.json.*
import kotlinx.serialization.json.Json

@SingleIn(AppGraph::class)
@DependencyGraph
interface AppGraph {

    val rootComponentFactory: RootComponent.Factory
    val storage: AppStorage
    val gatewayStore: GatewayStore
    val smsSender: SmsSender
    val gatewayApiClient: GatewayApiClient
    val smsRepository: SmsRepository

    @Provides
    fun provideStoreFactory(): StoreFactory =
        if (BuildConfig.DEBUG) LoggingStoreFactory(DefaultStoreFactory())
        else DefaultStoreFactory()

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
        smsSender: SmsSender,
        smsRepository: SmsRepository,
    ): GatewayStore = storeFactory.createGatewayStore(wsClient, storage, deviceInfo, smsSender, smsRepository)

    @DependencyGraph.Factory
    fun interface Factory {
        fun create(@Provides context: Context): AppGraph
    }
}
