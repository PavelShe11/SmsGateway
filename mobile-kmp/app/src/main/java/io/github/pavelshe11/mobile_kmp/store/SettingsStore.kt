package io.github.pavelshe11.mobile_kmp.store

import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import com.arkivanov.mvikotlin.core.store.SimpleBootstrapper
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.data.DeviceInfo
import io.github.pavelshe11.mobile_kmp.data.GatewayApiClient
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

interface SettingsStore : Store<SettingsStore.Intent, SettingsStore.State, SettingsStore.Label> {

    sealed interface Intent {
        data object Unbind : Intent
        data class SaveServerUrl(val url: String) : Intent
    }

    data class State(
        val serverUrl: String = "",
        val deviceName: String = "",
        val agentId: String = "",
        val appVersion: String = "",
        val urlError: String? = null,
    )

    sealed interface Label {
        data object Unbound : Label
        data object ServerUrlSaved : Label
    }
}

private sealed interface SettingsAction {
    data object LoadInitialState : SettingsAction
}

private sealed interface SettingsMsg {
    data class ServerUrlUpdated(val url: String) : SettingsMsg
    data class InitialStateLoaded(
        val serverUrl: String,
        val deviceName: String,
        val agentId: String,
        val appVersion: String,
    ) : SettingsMsg
    data class UrlErrorSet(val error: String?) : SettingsMsg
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
            is SettingsStore.Intent.SaveServerUrl -> saveServerUrl(intent.url)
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

    private fun saveServerUrl(url: String) {
        scope.launch {
            val trimmed = url.trim()
            val error = validateServerUrl(trimmed)
            if (error != null) {
                dispatch(SettingsMsg.UrlErrorSet(error))
                return@launch
            }
            storage.saveServerUrl(trimmed)
            dispatch(SettingsMsg.ServerUrlUpdated(trimmed))
            dispatch(SettingsMsg.UrlErrorSet(null))
            publish(SettingsStore.Label.ServerUrlSaved)
        }
    }
}

private object SettingsReducer : Reducer<SettingsStore.State, SettingsMsg> {
    override fun SettingsStore.State.reduce(msg: SettingsMsg): SettingsStore.State = when (msg) {
        is SettingsMsg.ServerUrlUpdated -> copy(serverUrl = msg.url)
        is SettingsMsg.InitialStateLoaded -> copy(
            serverUrl = msg.serverUrl,
            deviceName = msg.deviceName,
            agentId = msg.agentId,
            appVersion = msg.appVersion,
        )
        is SettingsMsg.UrlErrorSet -> copy(urlError = msg.error)
    }
}

fun StoreFactory.createSettingsStore(
    storage: AppStorage,
    apiClient: GatewayApiClient,
    deviceInfo: DeviceInfo,
): SettingsStore =
    object : SettingsStore, Store<SettingsStore.Intent, SettingsStore.State, SettingsStore.Label> by create(
        name = "SettingsStore",
        initialState = SettingsStore.State(),
        bootstrapper = SimpleBootstrapper(SettingsAction.LoadInitialState),
        executorFactory = { SettingsExecutor(storage, apiClient, deviceInfo) },
        reducer = SettingsReducer,
    ) {}
