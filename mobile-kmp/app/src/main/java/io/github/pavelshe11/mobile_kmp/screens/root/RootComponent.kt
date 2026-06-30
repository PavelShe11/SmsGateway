package io.github.pavelshe11.mobile_kmp.screens.root

import android.content.Intent
import com.arkivanov.decompose.ComponentContext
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
import kotlinx.serialization.Serializable

@AssistedInject
class RootComponent(
    @Assisted componentContext: ComponentContext,
    @Assisted private val onExitRequested: () -> Unit,
    @Assisted navConfig: Config,
    private val bindFactory: BindComponent.Factory,
    private val mainFactory: MainComponent.Factory,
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
            bindFactory.create(ctx, onBound = { nav.replaceAll(Config.Main) })
        )
        Config.Main -> Child.Main(
            mainFactory.create(ctx, onUnbound = { nav.replaceAll(Config.Bind) })
        )
    }
}
