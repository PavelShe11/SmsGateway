package io.github.pavelshe11.mobile_kmp.store

import com.arkivanov.essenty.statekeeper.StateKeeper
import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import com.arkivanov.mvikotlin.extensions.coroutines.states
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import dev.zacsweers.metro.Inject

interface MainStore : Store<MainStore.Intent, MainStore.State, MainStore.Label> {

    sealed interface Intent {
        data object StartConnection : Intent
        data object StopConnection : Intent
        data object OpenControlPanel : Intent
    }

    @Serializable
    data class State(
        val isConnected: Boolean = false,
        val connectionRequested: Boolean = false,
        val isSendingEnabled: Boolean = true,
        val queueCount: Int = 0,
        val serverUrl: String = "",
        val panelUrl: String = "",
    )

    sealed interface Label {
        data class OpenControlPanel(val url: String) : Label
    }
}

private sealed interface MainMsg {
    data class GatewayStateUpdated(val isConnected: Boolean) : MainMsg
    data class ConnectionRequestedChanged(val connectionRequested: Boolean) : MainMsg
    data class PanelUrlUpdated(val url: String) : MainMsg
    data class ServerUrlUpdated(val url: String) : MainMsg
    data class SendingEnabledUpdated(val isActive: Boolean) : MainMsg
    data class QueueCountUpdated(val count: Int) : MainMsg
}

private class MainExecutor(
    private val gatewayStore: GatewayStore,
) : CoroutineExecutor<MainStore.Intent, Nothing, MainStore.State, MainMsg, MainStore.Label>() {

    init {
        scope.launch {
            gatewayStore.states.collect { gs ->
                dispatch(MainMsg.GatewayStateUpdated(gs.isConnected))
                dispatch(MainMsg.ConnectionRequestedChanged(gs.connectionRequested))
                dispatch(MainMsg.PanelUrlUpdated(gs.panelUrl))
                dispatch(MainMsg.ServerUrlUpdated(gs.serverUrl))
                dispatch(MainMsg.SendingEnabledUpdated(gs.isSendingEnabled))
                dispatch(MainMsg.QueueCountUpdated(gs.queueCount))
            }
        }
    }

    override fun executeIntent(intent: MainStore.Intent) {
        when (intent) {
            MainStore.Intent.StartConnection -> gatewayStore.accept(GatewayStore.Intent.StartConnection)
            MainStore.Intent.StopConnection -> gatewayStore.accept(GatewayStore.Intent.StopConnection)
            MainStore.Intent.OpenControlPanel -> publish(MainStore.Label.OpenControlPanel(state().panelUrl))
        }
    }
}

private object MainReducer : Reducer<MainStore.State, MainMsg> {
    override fun MainStore.State.reduce(msg: MainMsg): MainStore.State = when (msg) {
        is MainMsg.GatewayStateUpdated -> copy(isConnected = msg.isConnected)
        is MainMsg.ConnectionRequestedChanged -> copy(connectionRequested = msg.connectionRequested)
        is MainMsg.PanelUrlUpdated -> copy(panelUrl = msg.url)
        is MainMsg.ServerUrlUpdated -> copy(serverUrl = msg.url)
        is MainMsg.SendingEnabledUpdated -> copy(isSendingEnabled = msg.isActive)
        is MainMsg.QueueCountUpdated -> copy(queueCount = msg.count)
    }
}

@Inject
class MainStoreFactory(
    private val gatewayStore: GatewayStore,
    private val storeFactory: StoreFactory,
) {
    fun create(stateKeeper: StateKeeper): MainStore =
        object : MainStore, Store<MainStore.Intent, MainStore.State, MainStore.Label> by storeFactory.create(
            name = NAME_STORE,
            initialState = stateKeeper.consume(NAME_STATE, MainStore.State.serializer()) ?: MainStore.State(),
            executorFactory = { MainExecutor(gatewayStore) },
            reducer = MainReducer,
        ) {}.also {
            stateKeeper.register(NAME_STATE, MainStore.State.serializer()) {
                it.state.copy(isConnected = false, connectionRequested = false)
            }
        }

    companion object {
        private const val NAME_STORE = "MainStore"
        private const val NAME_STATE = "MainStoreState"
    }
}
