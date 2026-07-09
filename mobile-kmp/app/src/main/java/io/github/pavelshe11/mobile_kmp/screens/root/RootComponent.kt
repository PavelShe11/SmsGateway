package io.github.pavelshe11.mobile_kmp.screens.root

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
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.mobile_kmp.screens.bind.BindComponent
import io.github.pavelshe11.mobile_kmp.screens.main.MainComponent
import io.github.pavelshe11.mobile_kmp.screens.permissions.PermissionsComponent
import kotlinx.serialization.Serializable

@AssistedInject
class RootComponent(
    @Assisted componentContext: ComponentContext,
    @Assisted private val onExitRequested: () -> Unit,
    @Assisted navConfig: Config,
    private val bindFactory: BindComponent.Factory,
    private val mainFactory: MainComponent.Factory,
    private val permissionsFactory: PermissionsComponent.Factory,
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

    init {
        backHandler.register(BackCallback(onBack = onExitRequested))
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
                onBound = { nav.replaceAll(Config.Main) },
                onShowPermissions = { showPermissions(PermissionsComponent.Config.Risk) },
            )
        )
        Config.Main -> Child.Main(
            mainFactory.create(
                ctx,
                onUnbound = { nav.replaceAll(Config.Bind) },
                onShowPermissions = ::showPermissions,
            )
        )
    }
}
