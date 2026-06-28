package io.github.pavelshe11.mobile_kmp.screens.root

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.decompose.router.stack.ChildStack
import com.arkivanov.decompose.router.stack.StackNavigation
import com.arkivanov.decompose.router.stack.childStack
import com.arkivanov.decompose.router.stack.replaceAll
import com.arkivanov.decompose.value.MutableValue
import com.arkivanov.decompose.value.Value
import com.arkivanov.essenty.backhandler.BackCallback
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.mobile_kmp.data.AppStorage
import io.github.pavelshe11.mobile_kmp.screens.bind.BindComponent
import io.github.pavelshe11.mobile_kmp.screens.main.MainComponent
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable

@AssistedInject
class RootComponent(
    @Assisted componentContext: ComponentContext,
    @Assisted private val onExitRequested: () -> Unit,
    private val storage: AppStorage,
    private val bindFactory: BindComponent.Factory,
    private val mainFactory: MainComponent.Factory,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(componentContext: ComponentContext, onExitRequested: () -> Unit): RootComponent
    }

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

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
            bindFactory.create(ctx, onBound = { nav.replaceAll(Config.Main) })
        )
        Config.Main -> Child.Main(
            mainFactory.create(ctx, onUnbound = { nav.replaceAll(Config.Bind) })
        )
    }
}
