package io.github.pavelshe11.mobile_kmp.store

import android.os.Build
import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.ktor.client.*
import io.ktor.client.call.*
import io.ktor.client.engine.okhttp.*
import io.ktor.client.plugins.contentnegotiation.*
import io.ktor.client.request.*
import io.ktor.http.*
import io.ktor.serialization.kotlinx.json.*
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

interface BindStore : Store<BindStore.Intent, BindStore.State, BindStore.Label> {

    sealed interface Intent {
        data class Bind(val url: String) : Intent
        data object ClearError : Intent
    }

    data class State(
        val isLoading: Boolean = false,
        val error: String? = null,
    )

    sealed interface Label {
        data object Bound : Label
    }
}

@Serializable
private data class BindResponse(val device_token: String, val api_url: String)

@Serializable
private data class ErrorResponse(val error: String? = null)

private sealed interface Result {
    data object Loading : Result
    data object Success : Result
    data class Error(val message: String) : Result
    data object ErrorCleared : Result
}

private class BindExecutor(
    private val storage: AppStorage,
    private val http: HttpClient,
) : CoroutineExecutor<BindStore.Intent, Nothing, BindStore.State, Result, BindStore.Label>() {

    override fun executeIntent(intent: BindStore.Intent) {
        when (intent) {
            is BindStore.Intent.Bind -> doBind(intent.url)
            BindStore.Intent.ClearError -> dispatch(Result.ErrorCleared)
        }
    }

    private fun doBind(connectUrl: String) {
        scope.launch {
            dispatch(Result.Loading)
            try {
                val deviceName = Build.MODEL
                val fullUrl = URLBuilder(connectUrl.trim()).apply {
                    parameters.append("name", deviceName)
                }.buildString()

                val response = http.get(fullUrl)

                if (response.status.value !in 200..299) {
                    val errBody = runCatching { response.body<ErrorResponse>() }.getOrNull()
                    dispatch(Result.Error(errBody?.error ?: "HTTP ${response.status.value}"))
                    return@launch
                }

                val body = response.body<BindResponse>()
                storage.saveDeviceToken(body.device_token)
                storage.saveServerUrl(body.api_url.trimEnd('/'))
                storage.saveDeviceName(deviceName)

                dispatch(Result.Success)
                publish(BindStore.Label.Bound)
            } catch (e: Exception) {
                dispatch(Result.Error(e.message ?: "Не удалось подключить устройство"))
            }
        }
    }
}

private object BindReducer : Reducer<BindStore.State, Result> {
    override fun BindStore.State.reduce(result: Result): BindStore.State = when (result) {
        Result.Loading      -> copy(isLoading = true, error = null)
        Result.Success      -> copy(isLoading = false)
        is Result.Error     -> copy(isLoading = false, error = result.message)
        Result.ErrorCleared -> copy(error = null)
    }
}

fun StoreFactory.createBindStore(storage: AppStorage): BindStore =
    object : BindStore, Store<BindStore.Intent, BindStore.State, BindStore.Label> by create(
        name = "BindStore",
        initialState = BindStore.State(),
        executorFactory = {
            BindExecutor(
                storage = storage,
                http = HttpClient(OkHttp) {
                    install(ContentNegotiation) {
                        json(Json { ignoreUnknownKeys = true })
                    }
                },
            )
        },
        reducer = BindReducer,
    ) {}
