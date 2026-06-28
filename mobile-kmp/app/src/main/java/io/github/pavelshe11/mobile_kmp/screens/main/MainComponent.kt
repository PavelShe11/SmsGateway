package io.github.pavelshe11.mobile_kmp.screens.main

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.decompose.router.stack.ChildStack
import com.arkivanov.decompose.router.stack.StackNavigation
import com.arkivanov.decompose.router.stack.bringToFront
import com.arkivanov.decompose.router.stack.childStack
import com.arkivanov.decompose.value.Value
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.mobile_kmp.screens.home.HomeComponent
import io.github.pavelshe11.mobile_kmp.screens.settings.SettingsComponent
import kotlinx.serialization.Serializable

@AssistedInject
class MainComponent(
    @Assisted componentContext: ComponentContext,
    @Assisted private val onUnbound: () -> Unit,
    private val homeFactory: HomeComponent.Factory,
    private val settingsFactory: SettingsComponent.Factory,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(componentContext: ComponentContext, onUnbound: () -> Unit): MainComponent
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

    fun showHome() = nav.bringToFront(Config.Home)
    fun showSettings() = nav.bringToFront(Config.Settings)

    private fun createChild(config: Config, ctx: ComponentContext): Child = when (config) {
        Config.Home -> Child.Home(homeFactory.create(ctx))
        Config.Settings -> Child.Settings(settingsFactory.create(ctx, onUnbound))
    }
}
