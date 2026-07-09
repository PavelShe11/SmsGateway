package io.github.pavelshe11.mobile_kmp.store

import com.arkivanov.essenty.statekeeper.StateKeeper
import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineBootstrapper
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

interface PermissionStore : Store<PermissionStore.Intent, PermissionStore.State, Nothing> {

    @Serializable
    data class State(val riskAccepted: Boolean = false)

    sealed interface Intent {
        data object AcceptRisk : Intent
    }
}

private sealed interface PermissionAction {
    data class RiskAcceptedLoaded(val value: Boolean) : PermissionAction
}

private sealed interface Msg {
    data class RiskSet(val value: Boolean) : Msg
}

private class PermissionBootstrapper(
    private val storage: AppStorage,
) : CoroutineBootstrapper<PermissionAction>() {
    override fun invoke() {
        scope.launch {
            val value = storage.riskAccepted.first()
            dispatch(PermissionAction.RiskAcceptedLoaded(value))
        }
    }
}

private class PermissionExecutor(
    private val storage: AppStorage,
) : CoroutineExecutor<PermissionStore.Intent, PermissionAction, PermissionStore.State, Msg, Nothing>() {

    override fun executeAction(action: PermissionAction) = when (action) {
        is PermissionAction.RiskAcceptedLoaded -> dispatch(Msg.RiskSet(action.value))
    }

    override fun executeIntent(intent: PermissionStore.Intent) = when (intent) {
        PermissionStore.Intent.AcceptRisk -> {
            val newValue = !state().riskAccepted
            dispatch(Msg.RiskSet(newValue))
            scope.launch { storage.saveRiskAccepted(newValue) }
            Unit
        }
    }
}

private object PermissionReducer : Reducer<PermissionStore.State, Msg> {
    override fun PermissionStore.State.reduce(msg: Msg): PermissionStore.State = when (msg) {
        is Msg.RiskSet -> copy(riskAccepted = msg.value)
    }
}

private const val NAME_STORE = "PermissionStore"
private const val NAME_STATE = "PermissionStoreState"

fun StoreFactory.createPermissionStore(storage: AppStorage, stateKeeper: StateKeeper): PermissionStore =
    object : PermissionStore,
        Store<PermissionStore.Intent, PermissionStore.State, Nothing> by create(
            name = NAME_STORE,
            initialState = stateKeeper.consume(NAME_STATE, PermissionStore.State.serializer()) ?: PermissionStore.State(),
            bootstrapper = PermissionBootstrapper(storage),
            executorFactory = { PermissionExecutor(storage) },
            reducer = PermissionReducer,
        ) {}.also {
            stateKeeper.register(NAME_STATE, PermissionStore.State.serializer()) { it.state }
        }
