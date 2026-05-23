package io.github.pavelshe11.mobile_kmp.store

import android.os.Build
import com.arkivanov.essenty.statekeeper.StateKeeper
import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.ktor.client.*
import io.ktor.client.call.*
import io.ktor.client.request.*
import io.ktor.http.*
import dev.zacsweers.metro.Inject
import kotlinx.coroutines.launch
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

interface BindStore : Store<BindStore.Intent, BindStore.State, BindStore.Label> {

    sealed interface Intent {
        data class Bind(val url: String) : Intent
        data object ClearError : Intent
    }

    @Serializable
    data class State(
        val isLoading: Boolean = false,
        val error: String? = null,
    )

    sealed interface Label {
        data object Bound : Label
    }
}

@Serializable
private data class BindResponse(
    @SerialName("device_id")
    val deviceId: String,
    @SerialName("short_device_id")
    val shortDeviceId: String,
    @SerialName("device_token")
    val deviceToken: String,
    @SerialName("api_url")
    val apiUrl: String
)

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
                storage.saveDeviceId(body.deviceId)
                storage.saveShortDeviceId(body.shortDeviceId)
                storage.saveDeviceToken(body.deviceToken)
                storage.saveServerUrl(body.apiUrl)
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
    override fun BindStore.State.reduce(msg: Result): BindStore.State = when (msg) {
        Result.Loading      -> copy(isLoading = true, error = null)
        Result.Success      -> copy(isLoading = false)
        is Result.Error     -> copy(isLoading = false, error = msg.message)
        Result.ErrorCleared -> copy(error = null)
    }
}

@Inject
class BindStoreFactory(
    private val storage: AppStorage,
    private val http: HttpClient,
    private val storeFactory: StoreFactory,
) {
    fun create(stateKeeper: StateKeeper): BindStore =
        object : BindStore, Store<BindStore.Intent, BindStore.State, BindStore.Label> by storeFactory.create(
            name = NAME_STORE,
            initialState = stateKeeper.consume(NAME_STATE, BindStore.State.serializer()) ?: BindStore.State(),
            executorFactory = { BindExecutor(storage, http) },
            reducer = BindReducer,
        ) {}.also {
            stateKeeper.register(NAME_STATE, BindStore.State.serializer()) {
                it.state.copy(isLoading = false)
            }
        }

    companion object {
        private const val NAME_STORE = "BindStore"
        private const val NAME_STATE = "BindStoreState"
    }
}
