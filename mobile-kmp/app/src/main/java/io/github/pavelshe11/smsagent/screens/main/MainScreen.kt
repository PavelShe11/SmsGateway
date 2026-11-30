package io.github.pavelshe11.smsagent.screens.main

import androidx.compose.animation.core.tween
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Home
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.outlined.Home
import androidx.compose.material.icons.outlined.Settings
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import com.arkivanov.decompose.extensions.compose.stack.Children
import com.arkivanov.decompose.extensions.compose.stack.animation.fade
import com.arkivanov.decompose.extensions.compose.stack.animation.stackAnimation
import com.arkivanov.decompose.extensions.compose.subscribeAsState
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.screens.home.HomeScreen
import io.github.pavelshe11.smsagent.screens.queue.QueueSheet
import io.github.pavelshe11.smsagent.screens.settings.SettingsScreen
import io.github.pavelshe11.smsagent.store.UnbindPhase
import io.github.pavelshe11.smsagent.ui.compose.UnbindSnackbarHost

@Composable
fun MainScreen(component: MainComponent) {
    val stack by component.stack.subscribeAsState()
    val queueSlot by component.queueSheet.subscribeAsState()
    val unbindPhase by component.unbindPhase.collectAsState()
    val isHome = stack.active.instance is MainComponent.Child.Home

    Scaffold(
        containerColor = MaterialTheme.colorScheme.background,
        // Верхние и боковые отступы берут сами вкладки (шапка рисуется под статус-баром),
        // нижний — NavigationBar, поэтому у самого Scaffold своих insets нет.
        contentWindowInsets = WindowInsets(0, 0, 0, 0),
        // Scaffold кладёт снекбар ровно над нав-баром, высота которого нигде не зашита.
        snackbarHost = {
            // Только свои фазы: отвязку из панели показывает экран привязки.
            UnbindSnackbarHost(
                phase = unbindPhase,
                visible = unbindPhase == UnbindPhase.IN_PROGRESS || unbindPhase == UnbindPhase.DONE,
            )
        },
        bottomBar = {
            NavigationBar {
                NavigationBarItem(
                    selected = isHome,
                    onClick = component::showHome,
                    icon = {
                        Icon(
                            imageVector = if (isHome) Icons.Filled.Home else Icons.Outlined.Home,
                            contentDescription = null,
                        )
                    },
                    label = { Text(stringResource(R.string.home_title)) },
                )
                NavigationBarItem(
                    selected = !isHome,
                    onClick = component::showSettings,
                    icon = {
                        Icon(
                            imageVector = if (isHome) Icons.Outlined.Settings else Icons.Filled.Settings,
                            contentDescription = null,
                        )
                    },
                    label = { Text(stringResource(R.string.settings_title)) },
                )
            }
        },
    ) { padding ->
        Children(
            stack = stack,
            modifier = Modifier.padding(padding).consumeWindowInsets(padding),
            animation = stackAnimation(fade(tween(durationMillis = 250))),
        ) { child ->
            when (val instance = child.instance) {
                is MainComponent.Child.Home -> HomeScreen(instance.component)
                is MainComponent.Child.Settings -> SettingsScreen(instance.component)
            }
        }
    }
    queueSlot.child?.instance?.also { QueueSheet(it) }
}
