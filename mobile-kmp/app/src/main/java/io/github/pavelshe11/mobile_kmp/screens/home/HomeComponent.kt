package io.github.pavelshe11.mobile_kmp.screens.home

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.decompose.router.slot.ChildSlot
import com.arkivanov.decompose.router.slot.SlotNavigation
import com.arkivanov.decompose.router.slot.activate
import com.arkivanov.decompose.router.slot.childSlot
import com.arkivanov.decompose.router.slot.dismiss
import com.arkivanov.decompose.value.Value
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.mobile_kmp.store.GatewayStore
import io.github.pavelshe11.mobile_kmp.screens.queue.QueueComponent
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.StateFlow
import kotlinx.serialization.Serializable

@AssistedInject
class HomeComponent(
    @Assisted componentContext: ComponentContext,
    private val gatewayStore: GatewayStore,
    private val queueFactory: QueueComponent.Factory,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(componentContext: ComponentContext): HomeComponent
    }

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

    val state: StateFlow<GatewayStore.State> = gatewayStore.stateFlow(scope)

    @Serializable
    private data object QueueConfig

    private val queueSheetNav = SlotNavigation<QueueConfig>()

    val queueSheet: Value<ChildSlot<*, QueueComponent>> = childSlot(
        source = queueSheetNav,
        serializer = null,
        handleBackButton = true,
    ) { _, ctx ->
        queueFactory.create(ctx, onClose = queueSheetNav::dismiss)
    }

    fun showQueue() = queueSheetNav.activate(QueueConfig)

    fun onToggleConnection() {
        val s = gatewayStore.state
        if (s.isConnected || s.connectionRequested) {
            gatewayStore.accept(GatewayStore.Intent.StopConnection)
        } else {
            gatewayStore.accept(GatewayStore.Intent.StartConnection)
        }
    }
}
