package io.github.pavelshe11.smsagent.screens.permissions

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import io.github.pavelshe11.smsagent.store.PermissionStore
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn

class ReviewComponent(
    ctx: ComponentContext,
    private val store: PermissionStore,
    val jumpActions: JumpActions,
) : ComponentContext by ctx {

    data class JumpActions(
        val risk: () -> Unit,
        val sms: () -> Unit,
        val phone: () -> Unit,
        val notifications: (() -> Unit)?,
        val default: () -> Unit,
        val background: () -> Unit,
    )

    data class State(val riskAccepted: Boolean)

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

    val state: StateFlow<State> = store.stateFlow(scope)
        .map { State(it.riskAccepted) }
        .stateIn(scope, SharingStarted.Eagerly, State(store.state.riskAccepted))
}
