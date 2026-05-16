package io.github.pavelshe11.mobile_kmp.decompose

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.core.instancekeeper.getStore
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.labels
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.store.SettingsStore
import io.github.pavelshe11.mobile_kmp.store.createSettingsStore
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import kotlin.coroutines.CoroutineContext

class SettingsComponent(
    componentContext: ComponentContext,
    mainContext: CoroutineContext,
    storeFactory: StoreFactory,
    storage: AppStorage,
    private val onUnbound: () -> Unit,
) : ComponentContext by componentContext {

    private val scope = coroutineScope(mainContext + SupervisorJob())

    private val store = instanceKeeper.getStore {
        storeFactory.createSettingsStore(storage)
    }

    val state: StateFlow<SettingsStore.State> = store.stateFlow(scope)

    init {
        scope.launch {
            store.labels.collect { label ->
                if (label is SettingsStore.Label.Unbound) onUnbound()
            }
        }
    }

    fun onIntent(intent: SettingsStore.Intent) = store.accept(intent)
}
