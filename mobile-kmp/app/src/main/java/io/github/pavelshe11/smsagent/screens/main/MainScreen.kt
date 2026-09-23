package io.github.pavelshe11.smsagent.screens.main

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.arkivanov.decompose.extensions.compose.stack.Children
import com.arkivanov.decompose.extensions.compose.subscribeAsState
import io.github.pavelshe11.smsagent.screens.home.HomeScreen
import io.github.pavelshe11.smsagent.screens.queue.QueueSheet
import io.github.pavelshe11.smsagent.screens.settings.SettingsScreen
import io.github.pavelshe11.smsagent.store.UnbindPhase
import io.github.pavelshe11.smsagent.ui.compose.UnbindSnackbarHost
import io.github.pavelshe11.smsagent.ui.theme.*

@Composable
fun MainScreen(component: MainComponent) {
    val stack by component.stack.subscribeAsState()
    val queueSlot by component.queueSheet.subscribeAsState()
    val unbindPhase by component.unbindPhase.collectAsState()
    val active = stack.active.instance
    Box(modifier = Modifier.fillMaxSize().background(Background)) {
        Children(stack) { child ->
            when (val instance = child.instance) {
                is MainComponent.Child.Home     -> HomeScreen(instance.component)
                is MainComponent.Child.Settings -> SettingsScreen(instance.component)
            }
        }
        // Снекбар и нав-бар одной колонкой: так он садится ровно над баром без магических
        // отступов — высота бара сама по себе не фиксирована (NavTab + navigationBarsPadding).
        Column(modifier = Modifier.align(Alignment.BottomStart).fillMaxWidth()) {
            // Только свои фазы: отвязку из панели показывает экран привязки.
            UnbindSnackbarHost(
                phase = unbindPhase,
                visible = unbindPhase == UnbindPhase.IN_PROGRESS || unbindPhase == UnbindPhase.DONE,
            )
            BottomNavBar(
                isHomeActive = active is MainComponent.Child.Home,
                onHomeClick = component::showHome,
                onSettingsClick = component::showSettings,
            )
        }
        queueSlot.child?.instance?.also { QueueSheet(it) }
    }
}

@Composable
private fun BottomNavBar(
    isHomeActive: Boolean,
    onHomeClick: () -> Unit,
    onSettingsClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Row(
        modifier = modifier
            .fillMaxWidth()
            .background(Background)
            .drawBehind {
                drawLine(color = Border, start = Offset(0f, 0f), end = Offset(size.width, 0f), strokeWidth = 1.dp.toPx())
            }
            .navigationBarsPadding(),
    ) {
        NavTab(
            label = "Главная",
            isActive = isHomeActive,
            onClick = onHomeClick,
            icon = { size, color -> NavHomeIcon(size, color) },
        )
        NavTab(
            label = "Настройки",
            isActive = !isHomeActive,
            onClick = onSettingsClick,
            icon = { size, color -> NavSettingsIcon(size, color) },
        )
    }
}

@Composable
private fun RowScope.NavTab(
    label: String,
    isActive: Boolean,
    onClick: () -> Unit,
    icon: @Composable (Dp, Color) -> Unit,
) {
    val color = if (isActive) TextPrimary else TextMuted
    Box(
        modifier = Modifier
            .weight(1f)
            .height(64.dp)
            .clickable(onClick = onClick),
    ) {
        Column(
            modifier = Modifier.fillMaxSize(),
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.Center,
        ) {
            icon(22.dp, color)
            Spacer(Modifier.height(4.dp))
            Text(label, fontSize = 11.sp, fontWeight = if (isActive) FontWeight.W800 else FontWeight.W500, color = color)
        }
    }
}

// ─── Canvas Icons ─────────────────────────────────────────────────────────────

@Composable
private fun NavHomeIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        val p = Path().apply {
            moveTo(4f * s, 11f * s); lineTo(12f * s, 4f * s); lineTo(20f * s, 11f * s)
            lineTo(20f * s, 20f * s); lineTo(15f * s, 20f * s); lineTo(15f * s, 14f * s)
            lineTo(9f * s, 14f * s); lineTo(9f * s, 20f * s); lineTo(4f * s, 20f * s); close()
        }
        drawPath(p, color = color, style = Stroke(width = 2f * s, cap = StrokeCap.Round, join = StrokeJoin.Round))
    }
}

@Composable
private fun NavSettingsIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        drawCircle(color = color, radius = 3f * s, center = center, style = Stroke(width = 1.8f * s))
        val path = Path()
        val n = 6
        val rOuter = 9.5f * s
        val rInner = 7.0f * s
        val toothAngle = Math.PI / n * 0.4
        val sectionAngle = 2.0 * Math.PI / n
        for (i in 0 until n) {
            val base = sectionAngle * i
            val a0 = base - toothAngle
            val a1 = base + toothAngle
            val a2 = base + sectionAngle - toothAngle
            fun fx(r: Float, a: Double) = (center.x + r * Math.cos(a)).toFloat()
            fun fy(r: Float, a: Double) = (center.y + r * Math.sin(a)).toFloat()
            if (i == 0) path.moveTo(fx(rOuter, a0), fy(rOuter, a0))
            else path.lineTo(fx(rOuter, a0), fy(rOuter, a0))
            path.lineTo(fx(rOuter, a1), fy(rOuter, a1))
            path.lineTo(fx(rInner, a1), fy(rInner, a1))
            path.lineTo(fx(rInner, a2), fy(rInner, a2))
            path.lineTo(fx(rOuter, a2), fy(rOuter, a2))
        }
        path.close()
        drawPath(path, color = color, style = Stroke(width = 1.6f * s, cap = StrokeCap.Round, join = StrokeJoin.Bevel))
    }
}
