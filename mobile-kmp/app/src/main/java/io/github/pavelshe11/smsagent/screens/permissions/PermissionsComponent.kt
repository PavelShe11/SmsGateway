package io.github.pavelshe11.smsagent.screens.permissions

import android.os.Build
import com.arkivanov.decompose.ComponentContext
import com.arkivanov.decompose.router.pages.ChildPages
import com.arkivanov.decompose.router.pages.Pages
import com.arkivanov.decompose.router.pages.PagesNavigation
import com.arkivanov.decompose.router.pages.childPages
import com.arkivanov.decompose.router.pages.select
import com.arkivanov.decompose.value.Value
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.core.store.StoreFactory
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.smsagent.data.AppStorage
import io.github.pavelshe11.smsagent.store.PermissionStore
import io.github.pavelshe11.smsagent.store.createPermissionStore
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.serialization.Serializable

@AssistedInject
class PermissionsComponent(
    @Assisted componentContext: ComponentContext,
    @Assisted private val selectedConfig: Config,
    @Assisted private val onDone: () -> Unit,
    private val storeFactory: StoreFactory,
    private val storage: AppStorage,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(
            componentContext: ComponentContext,
            selectedConfig: Config,
            onDone: () -> Unit,
        ): PermissionsComponent
    }

    @Serializable
    sealed interface Config {
        @Serializable data object Risk : Config
        @Serializable data object Sms : Config
        @Serializable data object Phone : Config
        @Serializable data object Notifications : Config
        @Serializable data object Default : Config
        @Serializable data object Background : Config
        @Serializable data object Review : Config
    }

    sealed interface Child {
        data class Risk(val component: RiskComponent) : Child
        data class Sms(val component: PermissionComponent) : Child
        data class Phone(val component: PermissionComponent) : Child
        data class Notifications(val component: PermissionComponent) : Child
        data class Default(val component: DefaultComponent) : Child
        data class Background(val component: PermissionComponent) : Child
        data class Review(val component: ReviewComponent) : Child
    }

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())
    private val store: PermissionStore = storeFactory.createPermissionStore(storage, stateKeeper)
    private val pagesNav = PagesNavigation<Config>()

    val pages: Value<ChildPages<Config, Child>> = childPages(
        source = pagesNav,
        serializer = Config.serializer(),
        initialPages = {
            val pages = buildList {
                add(Config.Risk)
                add(Config.Sms)
                add(Config.Phone)
                if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) add(Config.Notifications)
                add(Config.Default)
                add(Config.Background)
                add(Config.Review)
            }

            Pages(items = pages, selectedIndex = pages.indexOf(selectedConfig))
        },
        childFactory = ::createChild,
    )

    val riskAccepted: StateFlow<Boolean> = store.stateFlow(scope)
        .map { it.riskAccepted }
        .stateIn(scope, SharingStarted.Eagerly, store.state.riskAccepted)

    fun goNext() {
        val idx = pages.value.selectedIndex
        if (idx < pages.value.items.size - 1) pagesNav.select(idx + 1)
    }

    fun jumpTo(index: Int) = pagesNav.select(index)

    fun finish() = onDone()

    private fun createChild(config: Config, ctx: ComponentContext): Child = when (config) {
        Config.Risk -> Child.Risk(RiskComponent(ctx, store))
        Config.Sms -> Child.Sms(PermissionComponent(ctx))
        Config.Phone -> Child.Phone(PermissionComponent(ctx))
        Config.Notifications -> Child.Notifications(PermissionComponent(ctx))
        Config.Default -> Child.Default(DefaultComponent(ctx))
        Config.Background -> Child.Background(PermissionComponent(ctx))
        Config.Review -> Child.Review(
            ReviewComponent(
                ctx = ctx,
                store = store,
                jumpActions = ReviewComponent.JumpActions(
                    risk = { jumpToConfig(Config.Risk) },
                    sms = { jumpToConfig(Config.Sms) },
                    phone = { jumpToConfig(Config.Phone) },
                    notifications = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU)
                        ({ jumpToConfig(Config.Notifications) }) else null,
                    default = { jumpToConfig(Config.Default) },
                    background = { jumpToConfig(Config.Background) },
                ),
            )
        )
    }

    private fun jumpToConfig(config: Config) {
        val idx = pages.value.items.indexOfFirst { it.configuration == config }
        if (idx >= 0) pagesNav.select(idx)
    }
}
