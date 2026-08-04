package io.github.pavelshe11.mobile_kmp.screens.settings

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.decompose.router.slot.ChildSlot
import com.arkivanov.decompose.router.slot.SlotNavigation
import com.arkivanov.decompose.router.slot.activate
import com.arkivanov.decompose.router.slot.childSlot
import com.arkivanov.decompose.router.slot.dismiss
import com.arkivanov.decompose.value.Value
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.extensions.coroutines.labels
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.mobile_kmp.store.GatewayStore
import io.github.pavelshe11.mobile_kmp.store.GatewayState
import io.github.pavelshe11.mobile_kmp.store.GatewayIntent
import io.github.pavelshe11.mobile_kmp.store.GatewayLabel
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

@AssistedInject
class SettingsComponent(
    @Assisted componentContext: ComponentContext,
    private val gatewayStore: GatewayStore,
    @Assisted("unbound") private val onUnbound: () -> Unit,
    @Assisted("permissions") private val onShowSettingsDefaultApp: () -> Unit,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(
            componentContext: ComponentContext,
            @Assisted("unbound") onUnbound: () -> Unit,
            @Assisted("permissions") onShowSettingsDefaultApp: () -> Unit,
        ): SettingsComponent
    }

    fun showSettingsDefaultApp() = onShowSettingsDefaultApp()

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

    @Serializable
    private data object ConfirmSheetConfig

    private val confirmSheetNav = SlotNavigation<ConfirmSheetConfig>()

    val confirmSheet: Value<ChildSlot<*, UnbindConfirmComponent>> = childSlot(
        source = confirmSheetNav,
        serializer = null,
        handleBackButton = true,
    ) { _, ctx ->
        UnbindConfirmComponent(
            componentContext = ctx,
            onDismiss = confirmSheetNav::dismiss,
            onConfirm = {
                confirmSheetNav.dismiss()
                gatewayStore.accept(GatewayIntent.Unbind)
            },
        )
    }

    fun showConfirmSheet() = confirmSheetNav.activate(ConfirmSheetConfig)

    val state: StateFlow<GatewayState> = gatewayStore.stateFlow(scope)

    init {
        scope.launch {
            gatewayStore.labels.collect { label ->
                when (label) {
                    is GatewayLabel.Unbound -> onUnbound()
                }
            }
        }
    }

    fun onUrlDraftChange(url: String) {
        gatewayStore.accept(GatewayIntent.UpdateUrlDraft(url))
    }

    fun onSaveUrl() {
        gatewayStore.accept(GatewayIntent.SaveServerUrl(gatewayStore.state.urlDraft))
    }
}
