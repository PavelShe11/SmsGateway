package io.github.pavelshe11.mobile_kmp.screens.home

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.mobile_kmp.store.GatewayStore
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.StateFlow

@AssistedInject
class HomeComponent(
    @Assisted componentContext: ComponentContext,
    @Assisted val onShowQueue: () -> Unit,
    private val gatewayStore: GatewayStore,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(componentContext: ComponentContext, onShowQueue: () -> Unit): HomeComponent
    }

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

    val state: StateFlow<GatewayStore.State> = gatewayStore.stateFlow(scope)

    fun onToggleConnection() {
        val s = gatewayStore.state
        if (s.isConnected || s.connectionRequested) {
            gatewayStore.accept(GatewayStore.Intent.StopConnection)
        } else {
            gatewayStore.accept(GatewayStore.Intent.StartConnection)
        }
    }
}
