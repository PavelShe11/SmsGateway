package io.github.pavelshe11.smsagent.store

import android.content.Context
import android.os.Build
import com.arkivanov.essenty.statekeeper.StateKeeper
import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.data.BindHttpException
import io.github.pavelshe11.smsagent.repository.AccountRepository
import io.github.pavelshe11.smsagent.data.AppStorage
import io.github.pavelshe11.smsagent.data.DeviceInfo
import dev.zacsweers.metro.Inject
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

interface BindStore : Store<BindStore.Intent, BindStore.State, BindStore.Label> {

    enum class BindMethod { Paste, Qr }

    sealed interface Intent {
        data class Bind(val url: String) : Intent
        data object ClearError : Intent
        data class SetMode(val mode: BindMethod) : Intent
        data class QrDetected(val url: String) : Intent
        data class SetLink(val link: String) : Intent
    }

    @Serializable
    data class State(
        val isLoading: Boolean = false,
        val error: String? = null,
        val mode: BindMethod = BindMethod.Paste,
        val link: String = "",
    )

    sealed interface Label {
        data class QrScanned(val url: String) : Label
    }
}

private sealed interface Result {
    data object Loading : Result
    data object Success : Result
    data class Error(val message: String) : Result
    data object ErrorCleared : Result
    data class ModeChanged(val mode: BindStore.BindMethod) : Result
    data class LinkChanged(val link: String) : Result
}

private class BindExecutor(
    private val context: Context,
    private val appStorage: AppStorage,
    private val accountRepository: AccountRepository,
    private val deviceInfo: DeviceInfo,
) : CoroutineExecutor<BindStore.Intent, Nothing, BindStore.State, Result, BindStore.Label>() {

    override fun executeIntent(intent: BindStore.Intent) {
        when (intent) {
            is BindStore.Intent.Bind -> doBind(intent.url)
            BindStore.Intent.ClearError -> dispatch(Result.ErrorCleared)
            is BindStore.Intent.SetMode -> dispatch(Result.ModeChanged(intent.mode))
            is BindStore.Intent.SetLink -> dispatch(Result.LinkChanged(intent.link))
            is BindStore.Intent.QrDetected -> {
                dispatch(Result.ModeChanged(BindStore.BindMethod.Paste))
                dispatch(Result.LinkChanged(intent.url))
                publish(BindStore.Label.QrScanned(intent.url))
            }
        }
    }

    private fun doBind(connectUrl: String) {
        scope.launch {
            dispatch(Result.Loading)
            accountRepository.bind(connectUrl, Build.MODEL, deviceInfo.getAndroidId())
                .onSuccess { userId ->
                    dispatch(Result.Success)
                    appStorage.saveBound(userId)
                }.onFailure { e ->
                    val message = when (e) {
                        is BindHttpException -> context.getString(R.string.bind_error_http, e.statusCode)
                        else -> e.message ?: context.getString(R.string.bind_error_generic)
                    }
                    dispatch(Result.Error(message))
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
        is Result.ModeChanged -> copy(mode = msg.mode)
        is Result.LinkChanged -> copy(link = msg.link)
    }
}

@Inject
class BindStoreFactory(
    private val context: Context,
    private val appStorage: AppStorage,
    private val accountRepository: AccountRepository,
    private val deviceInfo: DeviceInfo,
    private val storeFactory: StoreFactory,
) {
    fun create(stateKeeper: StateKeeper): BindStore =
        object : BindStore, Store<BindStore.Intent, BindStore.State, BindStore.Label> by storeFactory.create(
            name = NAME_STORE,
            initialState = stateKeeper.consume(NAME_STATE, BindStore.State.serializer()) ?: BindStore.State(),
            executorFactory = { BindExecutor(context, appStorage, accountRepository, deviceInfo) },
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
