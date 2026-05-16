package io.github.pavelshe11.mobile_kmp.store

import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor

interface MainStore : Store<MainStore.Intent, MainStore.State, MainStore.Label> {

    sealed interface Intent {
        data object Reconnect : Intent
        data object OpenControlPanel : Intent
    }

    data class State(
        val isConnected: Boolean = true,
        val isSendingEnabled: Boolean = true,
        val queueCount: Int = 3,
        val serverUrl: String = "wss://sms.example.com",
    )

    sealed interface Label {
        data class OpenControlPanel(val url: String) : Label
    }
}

private sealed interface MainMsg

private class MainExecutor :
    CoroutineExecutor<MainStore.Intent, Nothing, MainStore.State, MainMsg, MainStore.Label>() {

    override fun executeIntent(intent: MainStore.Intent) {
        when (intent) {
            MainStore.Intent.Reconnect -> Unit
            MainStore.Intent.OpenControlPanel -> publish(MainStore.Label.OpenControlPanel(state().serverUrl))
        }
    }
}

private object MainReducer : Reducer<MainStore.State, MainMsg> {
    override fun MainStore.State.reduce(msg: MainMsg): MainStore.State = this
}

fun StoreFactory.createMainStore(): MainStore =
    object : MainStore, Store<MainStore.Intent, MainStore.State, MainStore.Label> by create(
        name = "MainStore",
        initialState = MainStore.State(),
        executorFactory = { MainExecutor() },
        reducer = MainReducer,
    ) {}
