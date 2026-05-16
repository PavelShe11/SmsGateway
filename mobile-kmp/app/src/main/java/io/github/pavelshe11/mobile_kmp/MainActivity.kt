package io.github.pavelshe11.mobile_kmp

import android.os.Bundle
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.CubicBezierEasing
import androidx.compose.animation.core.snap
import androidx.compose.animation.core.tween
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalFocusManager
import androidx.lifecycle.lifecycleScope
import com.arkivanov.decompose.defaultComponentContext
import com.arkivanov.decompose.extensions.compose.stack.Children
import com.arkivanov.decompose.extensions.compose.stack.animation.Direction
import com.arkivanov.decompose.extensions.compose.stack.animation.StackAnimator
import com.arkivanov.decompose.extensions.compose.stack.animation.fade
import com.arkivanov.decompose.extensions.compose.stack.animation.plus
import com.arkivanov.decompose.extensions.compose.stack.animation.scale
import com.arkivanov.decompose.extensions.compose.stack.animation.slide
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

        val graph = (application as SmsGatewayApp).graph
        var lastBackPressTime = 0L
        val root = RootComponent(
            componentContext = defaultComponentContext(),
            storeFactory = graph.storeFactory,
            storage = graph.storage,
            httpClient = graph.httpClient,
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
