package io.github.pavelshe11.mobile_kmp.di

import android.content.Context
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.logging.store.LoggingStoreFactory
import com.arkivanov.mvikotlin.main.store.DefaultStoreFactory
import dev.zacsweers.metro.DependencyGraph
import dev.zacsweers.metro.Provides
import io.github.pavelshe11.mobile_kmp.BuildConfig
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.ktor.client.*
import io.ktor.client.engine.okhttp.*
import io.ktor.client.plugins.contentnegotiation.*
import io.ktor.client.plugins.logging.*
import io.ktor.serialization.kotlinx.json.*
import kotlinx.serialization.json.Json

@DependencyGraph
interface AppGraph {

    val storage: AppStorage
    val storeFactory: StoreFactory
    val httpClient: HttpClient

    @Provides
    fun provideStoreFactory(): StoreFactory =
        if (BuildConfig.DEBUG) LoggingStoreFactory(DefaultStoreFactory())
        else DefaultStoreFactory()

    @Provides
    fun provideHttpClient(): HttpClient = HttpClient(OkHttp) {
        install(ContentNegotiation) {
            json(Json { ignoreUnknownKeys = true })
        }
        if (BuildConfig.DEBUG) {
            install(Logging) {
                level = LogLevel.ALL
            }
        }
    }

    @DependencyGraph.Factory
    fun interface Factory {
        fun create(@Provides context: Context): AppGraph
    }
}
