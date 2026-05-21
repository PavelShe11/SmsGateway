package io.github.pavelshe11.mobile_kmp.decompose

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.decompose.router.stack.ChildStack
import com.arkivanov.decompose.router.stack.StackNavigation
import com.arkivanov.decompose.router.stack.childStack
import com.arkivanov.decompose.router.stack.replaceAll
import com.arkivanov.decompose.value.MutableValue
import com.arkivanov.decompose.value.Value
import com.arkivanov.essenty.backhandler.BackCallback
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.core.store.StoreFactory
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.data.GatewayApiClient
import io.github.pavelshe11.mobile_kmp.store.GatewayStore
import io.ktor.client.HttpClient
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import kotlin.coroutines.CoroutineContext

class RootComponent(
    componentContext: ComponentContext,
    private val onExitRequested: () -> Unit,
    private val mainContext: CoroutineContext,
    private val storeFactory: StoreFactory,
    private val storage: AppStorage,
    private val httpClient: HttpClient,
    private val gatewayStore: GatewayStore,
    private val apiClient: GatewayApiClient,
) : ComponentContext by componentContext {

    private val scope = coroutineScope(mainContext + SupervisorJob())

    @Serializable
    private sealed interface Config {
        @Serializable data object Bind : Config
        @Serializable data object Main : Config
    }

    sealed interface Child {
        data class Bind(val component: BindComponent) : Child
        data class Main(val component: MainComponent) : Child
    }

    private val nav = StackNavigation<Config>()

    enum class NavDirection { FORWARD, BACKWARD }

    private val _animationsEnabled = MutableValue(false)
    val animationsEnabled: Value<Boolean> = _animationsEnabled

    private val _navDirection = MutableValue(NavDirection.FORWARD)
    val navDirection: Value<NavDirection> = _navDirection

    val stack: Value<ChildStack<*, Child>> = childStack(
        source = nav,
        serializer = Config.serializer(),
        initialConfiguration = Config.Bind,
        handleBackButton = true,
        childFactory = ::createChild,
    )

    init {
        scope.launch {
            val token = storage.deviceToken.first()
            if (!token.isNullOrEmpty()) nav.replaceAll(Config.Main) {
                _animationsEnabled.value = true
            } else {
                _animationsEnabled.value = true
            }
        }
        backHandler.register(BackCallback(onBack = onExitRequested))
    }

    private fun createChild(config: Config, ctx: ComponentContext): Child = when (config) {
        Config.Bind -> Child.Bind(
            BindComponent(
                ctx,
                storeFactory,
                storage,
                httpClient,
                onBound = {
                    _navDirection.value = NavDirection.FORWARD
                    nav.replaceAll(Config.Main)
                },
                mainContext = mainContext
            )
        )
        Config.Main -> Child.Main(
            MainComponent(
                ctx,
                mainContext,
                storeFactory,
                storage,
                gatewayStore,
                apiClient,
                onUnbound = {
                    _navDirection.value = NavDirection.BACKWARD
                    nav.replaceAll(Config.Bind)
                }
            )
        )
    }
}
