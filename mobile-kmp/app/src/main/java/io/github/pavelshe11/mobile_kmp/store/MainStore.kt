package io.github.pavelshe11.mobile_kmp.store

import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import com.arkivanov.mvikotlin.extensions.coroutines.states
import kotlinx.coroutines.launch

interface MainStore : Store<MainStore.Intent, MainStore.State, MainStore.Label> {

    sealed interface Intent {
        data object Reconnect : Intent
        data object OpenControlPanel : Intent
    }

    data class State(
        val isConnected: Boolean = false,
        val isSendingEnabled: Boolean = true,
        val queueCount: Int = 0,
        val serverUrl: String = "",
    )

    sealed interface Label {
        data class OpenControlPanel(val url: String) : Label
    }
}

private sealed interface MainMsg {
    data class GatewayStateUpdated(val isConnected: Boolean) : MainMsg
}

private class MainExecutor(
    private val gatewayStore: GatewayStore,
) : CoroutineExecutor<MainStore.Intent, Nothing, MainStore.State, MainMsg, MainStore.Label>() {

    init {
        scope.launch {
            gatewayStore.states.collect { gs ->
                dispatch(MainMsg.GatewayStateUpdated(gs.isConnected))
            }
        }
    }

    override fun executeIntent(intent: MainStore.Intent) {
        when (intent) {
            MainStore.Intent.Reconnect -> gatewayStore.accept(GatewayStore.Intent.StartConnection)
            MainStore.Intent.OpenControlPanel -> publish(MainStore.Label.OpenControlPanel(state().serverUrl))
        }
    }
}

private object MainReducer : Reducer<MainStore.State, MainMsg> {
    override fun MainStore.State.reduce(msg: MainMsg): MainStore.State = when (msg) {
        is MainMsg.GatewayStateUpdated -> copy(isConnected = msg.isConnected)
    }
}

fun StoreFactory.createMainStore(gatewayStore: GatewayStore): MainStore =
    object : MainStore, Store<MainStore.Intent, MainStore.State, MainStore.Label> by create(
        name = "MainStore",
        initialState = MainStore.State(),
        executorFactory = { MainExecutor(gatewayStore) },
        reducer = MainReducer,
    ) {}
