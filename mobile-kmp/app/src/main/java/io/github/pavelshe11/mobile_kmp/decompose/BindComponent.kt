package io.github.pavelshe11.mobile_kmp.decompose

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.core.instancekeeper.getStore
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.labels
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.ktor.client.HttpClient
import io.github.pavelshe11.mobile_kmp.store.BindStore
import io.github.pavelshe11.mobile_kmp.store.createBindStore
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch
import kotlin.coroutines.CoroutineContext

class BindComponent(
    componentContext: ComponentContext,
    storeFactory: StoreFactory,
    storage: AppStorage,
    httpClient: HttpClient,
    mainContext: CoroutineContext,
    private val onBound: () -> Unit,
) : ComponentContext by componentContext {

    private val scope = coroutineScope(mainContext + SupervisorJob())

    private val store = instanceKeeper.getStore {
        storeFactory.createBindStore(storage, httpClient)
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
