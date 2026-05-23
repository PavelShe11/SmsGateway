package io.github.pavelshe11.mobile_kmp

import android.os.Bundle
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalFocusManager
import androidx.lifecycle.lifecycleScope
import com.arkivanov.decompose.defaultComponentContext
import com.arkivanov.decompose.extensions.compose.stack.Children
import com.arkivanov.decompose.extensions.compose.stack.animation.stackAnimation
import com.arkivanov.decompose.extensions.compose.subscribeAsState
import io.github.pavelshe11.mobile_kmp.decompose.RootComponent
import io.github.pavelshe11.mobile_kmp.ui.screens.BindScreen
import io.github.pavelshe11.mobile_kmp.ui.screens.MainScreen
import io.github.pavelshe11.mobile_kmp.ui.theme.SmsGatewayTheme

class MainActivity : ComponentActivity() {

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()

        var lastBackPressTime = 0L
        val root = RootComponent(
            componentContext = defaultComponentContext(),
            storeFactory = appGraph.storeFactory,
            storage = appGraph.storage,
            httpClient = appGraph.httpClient,
            gatewayStore = appGraph.gatewayStore,
            apiClient = appGraph.gatewayApiClient,
            deviceInfo = appGraph.deviceInfo,
            mainContext = lifecycleScope.coroutineContext,
            onExitRequested = {
                val now = System.currentTimeMillis()
                if (now - lastBackPressTime < 1500L) {
                    this.finish()
                } else {
                    lastBackPressTime = now
                    Toast.makeText(this, "Повторите чтобы выйти", Toast.LENGTH_SHORT).show()
                }
            },
        )

        setContent {
            SmsGatewayTheme {
                val focusManager = LocalFocusManager.current
                val stack by root.stack.subscribeAsState()
                val animationsEnabled by root.animationsEnabled.subscribeAsState()
                Children(
                    modifier = Modifier
                        .fillMaxSize()
                        .pointerInput(Unit) { detectTapGestures { focusManager.clearFocus() } },
                    stack = stack,
                    animation = if (animationsEnabled) stackAnimation() else null,
                ) { child ->
                    when (val instance = child.instance) {
                        is RootComponent.Child.Bind -> BindScreen(instance.component)
                        is RootComponent.Child.Main -> MainScreen(instance.component)
                    }
                }
            }
        }
    }
}
