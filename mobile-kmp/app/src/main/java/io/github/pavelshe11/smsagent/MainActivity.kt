package io.github.pavelshe11.smsagent

import android.content.Intent
import android.os.Bundle
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalFocusManager
import androidx.core.splashscreen.SplashScreen.Companion.installSplashScreen
import androidx.lifecycle.lifecycleScope
import com.arkivanov.decompose.defaultComponentContext
import com.arkivanov.decompose.extensions.compose.stack.Children
import com.arkivanov.decompose.extensions.compose.stack.animation.stackAnimation
import com.arkivanov.decompose.extensions.compose.subscribeAsState
import io.github.pavelshe11.smsagent.screens.bind.BindScreen
import io.github.pavelshe11.smsagent.screens.main.MainScreen
import io.github.pavelshe11.smsagent.screens.permissions.PermissionsScreen
import io.github.pavelshe11.smsagent.screens.root.RootComponent
import io.github.pavelshe11.smsagent.screens.root.RootComponent.Config.Bind
import io.github.pavelshe11.smsagent.screens.root.RootComponent.Config.Main
import io.github.pavelshe11.smsagent.ui.theme.SmsAgentTheme
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

class MainActivity : ComponentActivity() {

    private lateinit var root: RootComponent
    private var lastBackPressTime = 0L

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        // root создаётся асинхронно в onCreate; если интент пришёл раньше, его подхватит корутина через getIntent()
        setIntent(intent)
        if (::root.isInitialized) root.handleIntent(intent)
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        val splashScreen = installSplashScreen()
        super.onCreate(savedInstanceState)
        enableEdgeToEdge(
            statusBarStyle = SystemBarStyle.dark(android.graphics.Color.TRANSPARENT),
            // Приложение только тёмное: без этого 3-кнопочная панель на светлой системе — белая плашка.
            navigationBarStyle = SystemBarStyle.dark(android.graphics.Color.TRANSPARENT),
        )

        var isReady by mutableStateOf(false)
        splashScreen.setKeepOnScreenCondition { !isReady }

        lifecycleScope.launch {
            val navConfig =
                if (appGraph.storage.activeUserId.first().isNullOrEmpty()) Bind else Main
            root = createRoot(navConfig = navConfig)
            root.handleIntent(intent)
            isReady = true
        }

        setContent {
            if (!isReady) return@setContent
            SmsAgentTheme {
                val focusManager = LocalFocusManager.current
                val stack by root.stack.subscribeAsState()
                val permissionsSlot by root.permissionsSlot.subscribeAsState()
                val permComponent = permissionsSlot.child?.instance

                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .pointerInput(Unit) { detectTapGestures { focusManager.clearFocus() } },
                ) {
                    Children(
                        modifier = Modifier.fillMaxSize(),
                        stack = stack,
                        animation = stackAnimation(),
                    ) { child ->
                        when (val instance = child.instance) {
                            is RootComponent.Child.Bind -> BindScreen(instance.component)
                            is RootComponent.Child.Main -> MainScreen(instance.component)
                        }
                    }
                }

                @OptIn(ExperimentalMaterial3Api::class)
                if (permComponent != null) {
                    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)
                    ModalBottomSheet(
                        onDismissRequest = permComponent::finish,
                        sheetState = sheetState,
                        containerColor = MaterialTheme.colorScheme.background,
                        dragHandle = null,
                    ) {
                        PermissionsScreen(permComponent)
                    }
                }
            }
        }
    }

    private fun createRoot(navConfig: RootComponent.Config = Bind) =
        appGraph.rootComponentFactory.create(
            componentContext = defaultComponentContext(),
            onExitRequested = {
                val now = System.currentTimeMillis()
                if (now - lastBackPressTime < 1500L) finish()
                else {
                    lastBackPressTime = now
                    Toast.makeText(this, R.string.exit_repeat_back, Toast.LENGTH_SHORT).show()
                }
            },
            navConfig = navConfig,
        )
}
