package io.github.pavelshe11.mobile_kmp.screens.bind

import android.content.Intent
import com.arkivanov.decompose.ComponentContext
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.core.instancekeeper.getStore
import com.arkivanov.mvikotlin.extensions.coroutines.labels
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.mobile_kmp.store.BindStore
import io.github.pavelshe11.mobile_kmp.store.BindStoreFactory
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch

@AssistedInject
class BindComponent(
    @Assisted componentContext: ComponentContext,
    private val bindStoreFactory: BindStoreFactory,
    @Assisted private val onBound: () -> Unit,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(componentContext: ComponentContext, onBound: () -> Unit): BindComponent
    }

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

    private val store = instanceKeeper.getStore {
        bindStoreFactory.create(stateKeeper)
    }

    val state: StateFlow<BindStore.State> = store.stateFlow(scope)

    init {
        scope.launch {
            store.labels.collect { label ->
                when (label) {
                    BindStore.Label.Bound -> onBound()
                    is BindStore.Label.QrScanned -> Unit
                }
            }
        }
    }

    fun handleIntent(intent: Intent?) = Unit

    fun onIntent(intent: BindStore.Intent) = store.accept(intent)
}
