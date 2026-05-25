package io.github.pavelshe11.mobile_kmp.decompose

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.core.instancekeeper.getStore
import com.arkivanov.mvikotlin.extensions.coroutines.labels
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.mobile_kmp.store.MainStore
import io.github.pavelshe11.mobile_kmp.store.MainStoreFactory
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.launch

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

    private val _openUrlEvent = MutableSharedFlow<String>(extraBufferCapacity = 1)
    val openUrlEvent: SharedFlow<String> = _openUrlEvent.asSharedFlow()

    init {
        scope.launch {
            store.labels.collect { label ->
                when (label) {
                    is MainStore.Label.OpenControlPanel -> if (label.url.isNotEmpty()) _openUrlEvent.tryEmit(label.url)
                }
            }
        }
    }

    fun onIntent(intent: MainStore.Intent) = store.accept(intent)
}
