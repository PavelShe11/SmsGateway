package io.github.pavelshe11.mobile_kmp.decompose

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.core.instancekeeper.getStore
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.labels
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.ktor.client.HttpClient
import io.github.pavelshe11.mobile_kmp.store.BindStore
import io.github.pavelshe11.mobile_kmp.store.BindStoreFactory
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch

class BindComponent @AssistedInject constructor(
    @Assisted componentContext: ComponentContext,
    storeFactory: StoreFactory,
    storage: AppStorage,
    httpClient: HttpClient,
    @Assisted private val onBound: () -> Unit,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(componentContext: ComponentContext, onBound: () -> Unit): BindComponent
    }

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

    private val store = instanceKeeper.getStore {
        BindStoreFactory(storage, httpClient, storeFactory).create(stateKeeper)
    }

    val state: StateFlow<BindStore.State> = store.stateFlow(scope)

    init {
        scope.launch {
            store.labels.collect { label ->
                if (label is BindStore.Label.Bound) onBound()
            }
        }
    }

    fun onIntent(intent: BindStore.Intent) = store.accept(intent)
}
