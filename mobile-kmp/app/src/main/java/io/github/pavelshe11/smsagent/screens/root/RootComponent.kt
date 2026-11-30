package io.github.pavelshe11.smsagent.screens.root

import android.content.Intent
import com.arkivanov.decompose.ComponentContext
import com.arkivanov.decompose.router.slot.ChildSlot
import com.arkivanov.decompose.router.slot.SlotNavigation
import com.arkivanov.decompose.router.slot.activate
import com.arkivanov.decompose.router.slot.childSlot
import com.arkivanov.decompose.router.slot.dismiss
import com.arkivanov.decompose.router.stack.ChildStack
import com.arkivanov.decompose.router.stack.StackNavigation
import com.arkivanov.decompose.router.stack.childStack
import com.arkivanov.decompose.router.stack.replaceAll
import com.arkivanov.decompose.value.Value
import com.arkivanov.essenty.backhandler.BackCallback
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.smsagent.data.AppStorage
import io.github.pavelshe11.smsagent.screens.bind.BindComponent
import io.github.pavelshe11.smsagent.screens.main.MainComponent
import io.github.pavelshe11.smsagent.screens.permissions.PermissionsComponent
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

@AssistedInject
class RootComponent(
    @Assisted componentContext: ComponentContext,
    @Assisted private val onExitRequested: () -> Unit,
    @Assisted navConfig: Config,
    private val bindFactory: BindComponent.Factory,
    private val mainFactory: MainComponent.Factory,
    private val permissionsFactory: PermissionsComponent.Factory,
    private val storage: AppStorage,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(
            componentContext: ComponentContext,
            onExitRequested: () -> Unit,
            navConfig: Config,
        ): RootComponent
    }

    @Serializable
    sealed interface Config {
        @Serializable data object Bind : Config
        @Serializable data object Main : Config
    }

    sealed interface Child {
        data class Bind(val component: BindComponent) : Child
        data class Main(val component: MainComponent) : Child
    }

    private val nav = StackNavigation<Config>()

    val stack: Value<ChildStack<*, Child>> = childStack(
        source = nav,
        serializer = Config.serializer(),
        initialConfiguration = navConfig,
        handleBackButton = true,
        childFactory = ::createChild,
    )

    @Serializable
    private data class PermissionsConfig(
        val selectedPageConfig: PermissionsComponent.Config
    )

    private val permissionsNav = SlotNavigation<PermissionsConfig>()

    val permissionsSlot: Value<ChildSlot<*, PermissionsComponent>> = childSlot(
        source = permissionsNav,
        serializer = null,
        handleBackButton = true,
    ) { config, ctx ->
        permissionsFactory.create(
            ctx,
            config.selectedPageConfig,
            onDone = { permissionsNav.dismiss() }
        )
    }

    fun showPermissions(
        selectedPageConfig: PermissionsComponent.Config
    ) = permissionsNav.activate(PermissionsConfig(selectedPageConfig))

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

    init {
        backHandler.register(BackCallback(onBack = onExitRequested))
        // WHY: единственный источник истины о привязке — activeUserId. Лейбл из стора доходил
        // сюда только через живой SettingsComponent, а 401 может прийти с любого экрана.
        scope.launch {
            storage.activeUserId.collect { userId ->
                val target = if (userId.isNullOrEmpty()) Config.Bind else Config.Main
                if (stack.value.active.configuration == target) return@collect
                if (target == Config.Bind) closeSheets()
                nav.replaceAll(target)
            }
        }
    }

    /** Шторки снимаются до смены стека: иначе владелец умирает раньше, чем они отыграют закрытие. */
    private suspend fun closeSheets() {
        (stack.value.active.instance as? Child.Main)?.component?.dismissSheets()
        permissionsNav.dismiss()
        // ponytail: фиксированная пауза вместо ожидания конца анимации ModalBottomSheet —
        // Compose о её завершении компоненту не сообщает. upgrade — если появится заметный
        // рассинхрон между закрытием шторки и сменой экрана.
        delay(SHEET_DISMISS_MILLIS)
    }

    fun handleIntent(intent: Intent?) {
        when (val child = stack.value.active.instance) {
            is Child.Main -> child.component.handleIntent(intent)
            is Child.Bind -> child.component.handleIntent(intent)
        }
    }

    private fun createChild(config: Config, ctx: ComponentContext): Child = when (config) {
        Config.Bind -> Child.Bind(
            bindFactory.create(
                componentContext = ctx,
                onShowPermissions = { showPermissions(PermissionsComponent.Config.Risk) },
            )
        )
        Config.Main -> Child.Main(
            mainFactory.create(
                ctx,
                onShowPermissions = ::showPermissions,
            )
        )
    }

    private companion object {
        const val SHEET_DISMISS_MILLIS = 250L
    }
}
