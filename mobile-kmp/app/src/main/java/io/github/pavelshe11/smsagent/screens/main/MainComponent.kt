package io.github.pavelshe11.smsagent.screens.main

import android.content.Intent
import com.arkivanov.decompose.ComponentContext
import com.arkivanov.decompose.router.slot.ChildSlot
import com.arkivanov.decompose.router.slot.SlotNavigation
import com.arkivanov.decompose.router.slot.activate
import com.arkivanov.decompose.router.slot.childSlot
import com.arkivanov.decompose.router.slot.dismiss
import com.arkivanov.decompose.router.stack.ChildStack
import com.arkivanov.decompose.router.stack.StackNavigation
import com.arkivanov.decompose.router.stack.bringToFront
import com.arkivanov.decompose.router.stack.childStack
import com.arkivanov.decompose.value.Value
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.smsagent.screens.home.HomeComponent
import io.github.pavelshe11.smsagent.screens.permissions.PermissionsComponent
import io.github.pavelshe11.smsagent.screens.queue.QueueComponent
import io.github.pavelshe11.smsagent.screens.settings.SettingsComponent
import io.github.pavelshe11.smsagent.store.GatewayStore
import io.github.pavelshe11.smsagent.store.UnbindPhase
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.serialization.Serializable

@AssistedInject
class MainComponent(
    @Assisted componentContext: ComponentContext,
    @Assisted("permissions") private val onShowPermissions: (PermissionsComponent.Config) -> Unit,
    private val homeFactory: HomeComponent.Factory,
    private val settingsFactory: SettingsComponent.Factory,
    private val queueFactory: QueueComponent.Factory,
    private val gatewayStore: GatewayStore,
) : ComponentContext by componentContext {

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

    /** Ведёт снекбар над нав-баром: крутилка, галочка, уход; см. GatewayExecutor.unbind. */
    val unbindPhase: StateFlow<UnbindPhase> =
        gatewayStore.stateFlow(scope)
            .map { it.unbindPhase }
            .stateIn(scope, SharingStarted.Eagerly, UnbindPhase.NONE)

    @AssistedFactory
    fun interface Factory {
        fun create(
            componentContext: ComponentContext,
            @Assisted("permissions") onShowPermissions: (PermissionsComponent.Config) -> Unit,
        ): MainComponent
    }

    @Serializable
    private sealed interface Config {
        @Serializable data object Home : Config
        @Serializable data object Settings : Config
    }

    sealed interface Child {
        data class Home(val component: HomeComponent) : Child
        data class Settings(val component: SettingsComponent) : Child
    }

    private val nav = StackNavigation<Config>()

    val stack: Value<ChildStack<*, Child>> = childStack(
        source = nav,
        serializer = Config.serializer(),
        initialConfiguration = Config.Home,
        handleBackButton = true,
        childFactory = ::createChild,
    )

    private data class QueueConfig(val tab: QueueComponent.QueueTab)

    private val queueSheetNav = SlotNavigation<QueueConfig>()

    val queueSheet: Value<ChildSlot<*, QueueComponent>> = childSlot(
        source = queueSheetNav,
        serializer = null,
        handleBackButton = true,
    ) { config, ctx ->
        queueFactory.create(ctx, onClose = queueSheetNav::dismiss, initialTab = config.tab)
    }

    fun handleIntent(intent: Intent?) {
        when (intent?.data?.toString()) {
            "smsagent://queue" -> showQueue()
            "smsagent://home" -> showHome()
        }
    }

    fun showQueue(tab: QueueComponent.QueueTab = QueueComponent.QueueTab.OUTGOING) =
        queueSheetNav.activate(QueueConfig(tab))
    fun showHome() = nav.bringToFront(Config.Home)
    fun showSettings() = nav.bringToFront(Config.Settings)

    /** Снимает шторки изнутри наружу: вложенные раньше своих. */
    fun dismissSheets() {
        queueSheet.value.child?.instance?.dismissSheets()
        (stack.value.active.instance as? Child.Settings)?.component?.dismissSheets()
        queueSheetNav.dismiss()
    }

    private fun createChild(config: Config, ctx: ComponentContext): Child = when (config) {
        // Плитки «Исходящие»/«Входящие» открывают очередь сразу на нужной вкладке.
        // Какая это вкладка — знает MainComponent, а не HomeComponent: компоненты
        // одного слоя друг о друге не знают, связывает их слой выше.
        Config.Home -> Child.Home(homeFactory.create(
            ctx,
            onShowOutgoingQueue = { showQueue(QueueComponent.QueueTab.OUTGOING) },
            onShowIncomingQueue = { showQueue(QueueComponent.QueueTab.INCOMING) },
            onShowPermissions = { onShowPermissions(PermissionsComponent.Config.Risk) }
        ))
        Config.Settings -> Child.Settings(settingsFactory.create(
            ctx,
            onShowSettingsDefaultApp = { onShowPermissions(PermissionsComponent.Config.Default) }
        ))
    }
}
