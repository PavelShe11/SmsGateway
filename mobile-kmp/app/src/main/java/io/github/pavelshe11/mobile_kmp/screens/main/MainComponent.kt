package io.github.pavelshe11.mobile_kmp.screens.main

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
import io.github.pavelshe11.mobile_kmp.screens.home.HomeComponent
import io.github.pavelshe11.mobile_kmp.screens.permissions.PermissionsComponent
import io.github.pavelshe11.mobile_kmp.screens.queue.QueueComponent
import io.github.pavelshe11.mobile_kmp.screens.settings.SettingsComponent
import kotlinx.serialization.Serializable

@AssistedInject
class MainComponent(
    @Assisted componentContext: ComponentContext,
    @Assisted("unbound") private val onUnbound: () -> Unit,
    @Assisted("permissions") private val onShowPermissions: (PermissionsComponent.Config) -> Unit,
    private val homeFactory: HomeComponent.Factory,
    private val settingsFactory: SettingsComponent.Factory,
    private val queueFactory: QueueComponent.Factory,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(
            componentContext: ComponentContext,
            @Assisted("unbound") onUnbound: () -> Unit,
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

    @Serializable
    private data object QueueConfig

    private val queueSheetNav = SlotNavigation<QueueConfig>()

    val queueSheet: Value<ChildSlot<*, QueueComponent>> = childSlot(
        source = queueSheetNav,
        serializer = null,
        handleBackButton = true,
    ) { _, ctx ->
        queueFactory.create(ctx, onClose = queueSheetNav::dismiss)
    }

    fun handleIntent(intent: Intent?) {
        when (intent?.data?.toString()) {
            "smsgateway://queue" -> showQueue()
            "smsgateway://home" -> showHome()
        }
    }

    fun showQueue() = queueSheetNav.activate(QueueConfig)
    fun showHome() = nav.bringToFront(Config.Home)
    fun showSettings() = nav.bringToFront(Config.Settings)

    private fun createChild(config: Config, ctx: ComponentContext): Child = when (config) {
        Config.Home -> Child.Home(homeFactory.create(
            ctx,
            onShowQueue = ::showQueue,
            onShowPermissions = { onShowPermissions(PermissionsComponent.Config.Risk) }
        ))
        Config.Settings -> Child.Settings(settingsFactory.create(
            ctx,
            onUnbound,
            onShowSettingsDefaultApp = { onShowPermissions(PermissionsComponent.Config.Default) }
        ))
    }
}
