package io.github.pavelshe11.mobile_kmp.store

import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import kotlinx.coroutines.launch

interface SettingsStore : Store<SettingsStore.Intent, SettingsStore.State, SettingsStore.Label> {

    sealed interface Intent {
        data object Unbind : Intent
        data class SaveServerUrl(val url: String) : Intent
    }

    data class State(
        val serverUrl: String = "https://sms.example.com",
        val deviceName: String = "Pixel 7 — Office",
        val agentId: String = "agt_84Jq2P",
        val appVersion: String = "1.0.0",
    )

    sealed interface Label {
        data object Unbound : Label
    }
}

private sealed interface SettingsMsg {
    data class ServerUrlUpdated(val url: String) : SettingsMsg
}

private class SettingsExecutor(
    private val storage: AppStorage,
) : CoroutineExecutor<SettingsStore.Intent, Nothing, SettingsStore.State, SettingsMsg, SettingsStore.Label>() {

    override fun executeIntent(intent: SettingsStore.Intent) {
        when (intent) {
            SettingsStore.Intent.Unbind -> scope.launch {
                storage.clearDevice()
                publish(SettingsStore.Label.Unbound)
            }
            is SettingsStore.Intent.SaveServerUrl -> scope.launch {
                storage.saveServerUrl(intent.url)
                dispatch(SettingsMsg.ServerUrlUpdated(intent.url))
            }
        }
    }
}

private object SettingsReducer : Reducer<SettingsStore.State, SettingsMsg> {
    override fun SettingsStore.State.reduce(msg: SettingsMsg): SettingsStore.State = when (msg) {
        is SettingsMsg.ServerUrlUpdated -> copy(serverUrl = msg.url)
    }
}

fun StoreFactory.createSettingsStore(storage: AppStorage): SettingsStore =
    object : SettingsStore, Store<SettingsStore.Intent, SettingsStore.State, SettingsStore.Label> by create(
        name = "SettingsStore",
        initialState = SettingsStore.State(),
        executorFactory = { SettingsExecutor(storage) },
        reducer = SettingsReducer,
    ) {}
