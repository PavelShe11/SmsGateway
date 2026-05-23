package io.github.pavelshe11.mobile_kmp.decompose

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.decompose.router.stack.ChildStack
import com.arkivanov.decompose.router.stack.StackNavigation
import com.arkivanov.decompose.router.stack.bringToFront
import com.arkivanov.decompose.router.stack.childStack
import com.arkivanov.decompose.value.Value
import com.arkivanov.mvikotlin.core.store.StoreFactory
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.data.DeviceInfo
import io.github.pavelshe11.mobile_kmp.data.GatewayApiClient
import io.github.pavelshe11.mobile_kmp.store.GatewayStore
import kotlinx.serialization.Serializable
import kotlin.coroutines.CoroutineContext

class MainComponent(
    componentContext: ComponentContext,
    private val mainContext: CoroutineContext,
    private val storeFactory: StoreFactory,
    private val storage: AppStorage,
    private val gatewayStore: GatewayStore,
    private val apiClient: GatewayApiClient,
    private val deviceInfo: DeviceInfo,
    private val onUnbound: () -> Unit,
) : ComponentContext by componentContext {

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
        Config.Home -> Child.Home(
            HomeComponent(ctx, mainContext, storeFactory, gatewayStore)
        )
        Config.Settings -> Child.Settings(
            SettingsComponent(ctx, mainContext, storeFactory, storage, apiClient, gatewayStore, deviceInfo, onUnbound)
        )
    }
}
