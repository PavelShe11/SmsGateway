package io.github.pavelshe11.mobile_kmp.decompose

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.decompose.router.slot.ChildSlot
import com.arkivanov.decompose.router.slot.SlotNavigation
import com.arkivanov.decompose.router.slot.activate
import com.arkivanov.decompose.router.slot.childSlot
import com.arkivanov.decompose.router.slot.dismiss
import com.arkivanov.decompose.value.Value
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.core.instancekeeper.getStore
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.labels
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.data.DeviceInfo
import io.github.pavelshe11.mobile_kmp.data.GatewayApiClient
import io.github.pavelshe11.mobile_kmp.store.GatewayStore
import io.github.pavelshe11.mobile_kmp.store.SettingsStore
import io.github.pavelshe11.mobile_kmp.store.createSettingsStore
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

class SettingsComponent @AssistedInject constructor(
    @Assisted componentContext: ComponentContext,
    storeFactory: StoreFactory,
    storage: AppStorage,
    apiClient: GatewayApiClient,
    private val gatewayStore: GatewayStore,
    private val deviceInfo: DeviceInfo,
    @Assisted private val onUnbound: () -> Unit,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(componentContext: ComponentContext, onUnbound: () -> Unit): SettingsComponent
    }

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

    private val store = instanceKeeper.getStore {
        storeFactory.createSettingsStore(storage, apiClient, deviceInfo)
    }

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
                store.accept(SettingsStore.Intent.Unbind)
            },
        )
    }

    fun showConfirmSheet() = confirmSheetNav.activate(ConfirmSheetConfig)

    val state: StateFlow<SettingsStore.State> = store.stateFlow(scope)

    init {
        scope.launch {
            store.labels.collect { label ->
                when (label) {
                    is SettingsStore.Label.Unbound -> onUnbound()
                    is SettingsStore.Label.ServerUrlSaved -> reconnectGateway()
                }
            }
        }
    }

    private fun reconnectGateway() {
        gatewayStore.accept(GatewayStore.Intent.StopConnection)
        gatewayStore.accept(GatewayStore.Intent.StartConnection)
    }

    fun onIntent(intent: SettingsStore.Intent) = store.accept(intent)
}
