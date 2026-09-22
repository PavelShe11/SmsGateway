package io.github.pavelshe11.smsagent.screens.home

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.smsagent.data.AppStorage
import io.github.pavelshe11.smsagent.store.GatewayStore
import io.github.pavelshe11.smsagent.store.GatewayState
import io.github.pavelshe11.smsagent.store.GatewayIntent
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.stateIn

@AssistedInject
class HomeComponent(
    @Assisted componentContext: ComponentContext,
    @Assisted("queueOut") val onShowOutgoingQueue: () -> Unit,
    @Assisted("queueIn") val onShowIncomingQueue: () -> Unit,
    @Assisted("permissions") val onShowPermissions: () -> Unit,
    private val gatewayStore: GatewayStore,
    private val storage: AppStorage,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(
            componentContext: ComponentContext,
            @Assisted("queueOut") onShowOutgoingQueue: () -> Unit,
            @Assisted("queueIn") onShowIncomingQueue: () -> Unit,
            @Assisted("permissions") onShowPermissions: () -> Unit,
        ): HomeComponent
    }

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

    val state: StateFlow<GatewayState> = gatewayStore.stateFlow(scope)

    val isRiskAccepted: StateFlow<Boolean> = storage.riskAccepted
        .stateIn(scope, SharingStarted.Eagerly, false)

    fun onToggleConnection() {
        val s = gatewayStore.state
        if (s.isConnected || s.connectionRequested) {
            gatewayStore.accept(GatewayIntent.StopConnection)
        } else {
            gatewayStore.accept(GatewayIntent.StartConnection)
        }
    }
}
