package io.github.pavelshe11.mobile_kmp.decompose

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.core.instancekeeper.getStore
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import io.github.pavelshe11.mobile_kmp.store.GatewayStore
import io.github.pavelshe11.mobile_kmp.store.MainStore
import io.github.pavelshe11.mobile_kmp.store.createMainStore
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.StateFlow
import kotlin.coroutines.CoroutineContext

class HomeComponent(
    componentContext: ComponentContext,
    mainContext: CoroutineContext,
    storeFactory: StoreFactory,
    gatewayStore: GatewayStore,
) : ComponentContext by componentContext {

    private val scope = coroutineScope(mainContext + SupervisorJob())

    private val store = instanceKeeper.getStore { storeFactory.createMainStore(gatewayStore) }

    val state: StateFlow<MainStore.State> = store.stateFlow(scope)

    fun onIntent(intent: MainStore.Intent) = store.accept(intent)
}
