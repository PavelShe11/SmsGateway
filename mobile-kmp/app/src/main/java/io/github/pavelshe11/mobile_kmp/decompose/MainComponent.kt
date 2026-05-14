package io.github.pavelshe11.mobile_kmp.decompose

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch
import kotlin.coroutines.CoroutineContext

class MainComponent(
    componentContext: ComponentContext,
    mainContext: CoroutineContext,
    private val storage: AppStorage,
    private val onLoggedOut: () -> Unit,
) : ComponentContext by componentContext {

    private val scope = coroutineScope(mainContext + SupervisorJob())

    val deviceName: StateFlow<String> = storage.deviceName
        .map { it ?: "" }
        .stateIn(scope, SharingStarted.Eagerly, "")

    fun logout() {
        scope.launch {
            storage.clearDevice()
            onLoggedOut()
        }
    }
}
