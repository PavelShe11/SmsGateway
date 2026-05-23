package io.github.pavelshe11.mobile_kmp.store

import com.arkivanov.essenty.statekeeper.StateKeeper
import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import com.arkivanov.mvikotlin.core.store.SimpleBootstrapper
import kotlinx.serialization.Serializable
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.data.DeviceInfo
import io.github.pavelshe11.mobile_kmp.data.GatewayApiClient
import dev.zacsweers.metro.Inject
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

interface SettingsStore : Store<SettingsStore.Intent, SettingsStore.State, SettingsStore.Label> {

    sealed interface Intent {
        data object Unbind : Intent
        data class UpdateDraftUrl(val url: String) : Intent
        data object SaveServerUrl : Intent
    }

    @Serializable
    data class State(
        val serverUrl: String = "",
        val urlDraft: String = "",
        val deviceName: String = "",
        val agentId: String = "",
        val appVersion: String = "",
    )

    sealed interface Label {
        data object Unbound : Label
        data object ServerUrlSaved : Label
        data class UrlValidationError(val message: String) : Label
    }
}

private sealed interface SettingsAction {
    data object LoadInitialState : SettingsAction
}

private sealed interface SettingsMsg {
    data class ServerUrlUpdated(val url: String) : SettingsMsg
    data class UrlDraftUpdated(val url: String) : SettingsMsg
    data class InitialStateLoaded(
        val serverUrl: String,
        val deviceName: String,
        val agentId: String,
        val appVersion: String,
    ) : SettingsMsg
}

private fun validateServerUrl(url: String): String? {
    val trimmed = url.trim()
    if (trimmed.isEmpty()) return "Адрес не может быть пустым"
    if (trimmed.contains(' ')) return "Адрес не должен содержать пробелы"
    if (!trimmed.startsWith("http://") && !trimmed.startsWith("https://")) {
        return "Адрес должен начинаться с http:// или https://"
    }
    return null
}

private class SettingsExecutor(
    private val storage: AppStorage,
    private val apiClient: GatewayApiClient,
    private val deviceInfo: DeviceInfo,
) : CoroutineExecutor<SettingsStore.Intent, SettingsAction, SettingsStore.State, SettingsMsg, SettingsStore.Label>() {

    override fun executeAction(action: SettingsAction) {
        if (action is SettingsAction.LoadInitialState) loadInitialState()
    }

    private fun loadInitialState() {
        scope.launch {
            val serverUrl = storage.serverUrl.first() ?: ""
            val deviceName = storage.deviceName.first() ?: ""
            val agentId = storage.shortDeviceId.first() ?: ""
            val appVersion = deviceInfo.getAppVersion()
            dispatch(SettingsMsg.InitialStateLoaded(serverUrl, deviceName, agentId, appVersion))
        }
    }

    override fun executeIntent(intent: SettingsStore.Intent) {
        when (intent) {
            SettingsStore.Intent.Unbind -> unbind()
            is SettingsStore.Intent.UpdateDraftUrl -> dispatch(SettingsMsg.UrlDraftUpdated(intent.url))
            SettingsStore.Intent.SaveServerUrl -> saveServerUrl()
        }
    }

    private fun unbind() {
        scope.launch {
            val apiUrl = storage.serverUrl.first()
            val deviceId = storage.deviceId.first()
            val token = storage.deviceToken.first()
            if (apiUrl != null && deviceId != null && token != null) {
                apiClient.deleteDevice(apiUrl, deviceId, token)
            }
            storage.clearDevice()
            publish(SettingsStore.Label.Unbound)
        }
    }

    private fun saveServerUrl() {
        scope.launch {
            val trimmed = state().urlDraft.trim()
            val error = validateServerUrl(trimmed)
            if (error != null) {
                publish(SettingsStore.Label.UrlValidationError(error))
                return@launch
            }
            storage.saveServerUrl(trimmed)
            dispatch(SettingsMsg.ServerUrlUpdated(trimmed))
            publish(SettingsStore.Label.ServerUrlSaved)
        }
    }
}

private object SettingsReducer : Reducer<SettingsStore.State, SettingsMsg> {
    override fun SettingsStore.State.reduce(msg: SettingsMsg): SettingsStore.State = when (msg) {
        is SettingsMsg.ServerUrlUpdated -> copy(serverUrl = msg.url)
        is SettingsMsg.UrlDraftUpdated -> copy(urlDraft = msg.url)
        is SettingsMsg.InitialStateLoaded -> copy(
            serverUrl = msg.serverUrl,
            urlDraft = msg.serverUrl,
            deviceName = msg.deviceName,
            agentId = msg.agentId,
            appVersion = msg.appVersion,
        )
    }
}

@Inject
class SettingsStoreFactory(
    private val storage: AppStorage,
    private val apiClient: GatewayApiClient,
    private val deviceInfo: DeviceInfo,
    private val storeFactory: StoreFactory,
) {
    fun create(stateKeeper: StateKeeper): SettingsStore =
        object : SettingsStore, Store<SettingsStore.Intent, SettingsStore.State, SettingsStore.Label> by storeFactory.create(
            name = NAME_STORE,
            initialState = stateKeeper.consume(NAME_STATE, SettingsStore.State.serializer()) ?: SettingsStore.State(),
            bootstrapper = SimpleBootstrapper(SettingsAction.LoadInitialState),
            executorFactory = { SettingsExecutor(storage, apiClient, deviceInfo) },
            reducer = SettingsReducer,
        ) {}.also {
            stateKeeper.register(NAME_STATE, SettingsStore.State.serializer()) {
                it.state
            }
        }

    companion object {
        private const val NAME_STORE = "SettingsStore"
        private const val NAME_STATE = "SettingsStoreState"
    }
}
