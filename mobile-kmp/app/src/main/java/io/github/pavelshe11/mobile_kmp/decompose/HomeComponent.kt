package io.github.pavelshe11.mobile_kmp.decompose

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.core.instancekeeper.getStore
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.mobile_kmp.store.MainStore
import io.github.pavelshe11.mobile_kmp.store.MainStoreFactory
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.StateFlow

@AssistedInject
class HomeComponent(
    @Assisted componentContext: ComponentContext,
    private val mainStoreFactory: MainStoreFactory,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(componentContext: ComponentContext): HomeComponent
    }

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

    private val store = instanceKeeper.getStore {
        mainStoreFactory.create(stateKeeper)
    }

    val state: StateFlow<MainStore.State> = store.stateFlow(scope)

    fun onIntent(intent: MainStore.Intent) = store.accept(intent)
}
