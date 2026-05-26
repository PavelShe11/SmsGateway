package io.github.pavelshe11.mobile_kmp.ui.screens

import android.content.Intent
import android.net.Uri
import androidx.compose.animation.core.*
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pavelshe11.mobile_kmp.decompose.HomeComponent
import io.github.pavelshe11.mobile_kmp.store.MainStore
import io.github.pavelshe11.mobile_kmp.ui.theme.*

@Composable
fun HomeScreen(component: HomeComponent) {
    val state by component.state.collectAsState()
    val context = LocalContext.current
    LaunchedEffect(component) {
        component.openUrlEvent.collect { url ->
            context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
        }
    }
    HomeScreenContent(
        state = state,
        onOpenControlPanel = { component.onIntent(MainStore.Intent.OpenControlPanel) },
        onReconnect = { component.onIntent(MainStore.Intent.Reconnect) },
    )
}

@Composable
internal fun HomeScreenContent(
    state: MainStore.State,
    onOpenControlPanel: () -> Unit = {},
    onReconnect: () -> Unit = {},
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(Background)
            .statusBarsPadding()
            .verticalScroll(rememberScrollState()),
    ) {
        Text(
            text = "Агент",
            fontSize = 28.sp,
            fontWeight = FontWeight.W900,
            letterSpacing = (-0.6).sp,
            color = TextPrimary,
            modifier = Modifier.padding(horizontal = 24.dp, vertical = 16.dp),
        )
        Column(
            modifier = Modifier.padding(horizontal = 20.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            ConnectionCard(isConnected = state.isConnected, serverUrl = state.serverUrl, onReconnect = onReconnect)
            SendingCard(isSendingEnabled = state.isSendingEnabled)
            QueueCard(queueCount = state.queueCount)
            Spacer(Modifier.height(8.dp))
            OutlinedButton(
                onClick = onOpenControlPanel,
                enabled = state.panelUrl.isNotEmpty(),
                modifier = Modifier
                    .fillMaxWidth()
                    .height(56.dp),
                shape = CircleShape,
                border = androidx.compose.foundation.BorderStroke(1.5.dp, if (state.panelUrl.isNotEmpty()) Accent else Border),
                colors = ButtonDefaults.outlinedButtonColors(contentColor = if (state.panelUrl.isNotEmpty()) Accent else TextMuted),
            ) {
                Text(
                    "Открыть панель управления",
                    fontSize = 16.sp,
                    fontWeight = FontWeight.W700,
                    letterSpacing = (-0.2).sp
                )
                Spacer(Modifier.width(8.dp))
                ExternalLinkIcon(size = 18.dp, color = Accent)
            }
            Spacer(Modifier.height(8.dp))
        }
    }
}

@Composable
private fun ConnectionCard(isConnected: Boolean, serverUrl: String, onReconnect: () -> Unit) {
    val statusColor = if (isConnected) Success else TextMuted
    val infiniteTransition = rememberInfiniteTransition(label = "ring")
    val ringScale by infiniteTransition.animateFloat(
        initialValue = 1f, targetValue = 2.6f,
        animationSpec = infiniteRepeatable(tween(2000, easing = LinearEasing)),
        label = "ring_scale",
    )
    val ringAlpha by infiniteTransition.animateFloat(
        initialValue = 0.6f, targetValue = 0f,
        animationSpec = infiniteRepeatable(tween(2000, easing = LinearEasing)),
        label = "ring_alpha",
    )
    StatusCard {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text(
                "СОЕДИНЕНИЕ С СЕРВЕРОМ",
                fontSize = 11.sp,
                fontWeight = FontWeight.W700,
                letterSpacing = 0.7.sp,
                color = TextSecondary
            )
        }
        Spacer(Modifier.height(4.dp))
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.SpaceBetween,
            modifier = Modifier.fillMaxWidth()
        ) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                Box(contentAlignment = Alignment.Center, modifier = Modifier.size(14.dp)) {
                    if (isConnected) {
                        Canvas(modifier = Modifier.size(14.dp)) {
                            drawCircle(
                                color = statusColor.copy(alpha = ringAlpha),
                                radius = (size.minDimension / 2) * ringScale
                            )
                        }
                    }
                    Box(modifier = Modifier
                        .size(14.dp)
                        .clip(CircleShape)
                        .background(statusColor))
                }
                Text(
                    if (isConnected) "Online" else "Offline",
                    fontSize = 32.sp,
                    fontWeight = FontWeight.W900,
                    letterSpacing = (-0.8).sp,
                    color = TextPrimary
                )
            }

            IconButton(onReconnect) {
                RefreshIcon(size = 16.dp, color = TextMuted)
            }
        }
        Spacer(Modifier.height(4.dp))
        Text(
            serverUrl,
            fontSize = 12.sp, fontWeight = FontWeight.W600, color = TextMuted,
        )
    }
}

@Composable
private fun SendingCard(isSendingEnabled: Boolean) {
    val iconBg = if (isSendingEnabled) AccentMuted else SurfaceLight
    val iconColor = if (isSendingEnabled) Accent else TextMuted
    StatusCard {
        Row(
            verticalAlignment = Alignment.Top,
            horizontalArrangement = Arrangement.spacedBy(14.dp)
        ) {
            Box(
                modifier = Modifier
                    .padding(top = 8.dp)
                    .size(40.dp)
                    .clip(RoundedCornerShape(12.dp))
                    .background(iconBg), contentAlignment = Alignment.Center
            ) {
                PulseIcon(size = 20.dp, color = iconColor)
            }
            Column {
                Row {
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            "ОТПРАВКА SMS",
                            fontSize = 11.sp,
                            fontWeight = FontWeight.W700,
                            letterSpacing = 0.7.sp,
                            color = TextSecondary
                        )
                        Text(
                            if (isSendingEnabled) "Включена" else "Отключена",
                            fontSize = 16.sp,
                            fontWeight = FontWeight.W800,
                            letterSpacing = (-0.3).sp,
                            color = TextPrimary
                        )
                    }
                    Switch(isSendingEnabled, {}, enabled = false)
                }
                Text(
                    "Управляется из веб-панели",
                    fontSize = 12.sp,
                    fontWeight = FontWeight.W500,
                    color = TextMuted
                )
            }
        }
    }
}

@Composable
private fun QueueCard(queueCount: Int) {
    val infiniteTransition = rememberInfiniteTransition(label = "pulse")
    val dotAlpha by infiniteTransition.animateFloat(
        initialValue = 1f, targetValue = 0.3f,
        animationSpec = infiniteRepeatable(tween(750, easing = LinearEasing), RepeatMode.Reverse),
        label = "dot_alpha",
    )
    StatusCard {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.Bottom
        ) {
            Column {
                Text(
                    "В ОЧЕРЕДИ",
                    fontSize = 11.sp,
                    fontWeight = FontWeight.W700,
                    letterSpacing = 0.7.sp,
                    color = TextSecondary
                )
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Row(
                        verticalAlignment = Alignment.Bottom,
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        Text(
                            queueCount.toString(),
                            fontSize = 56.sp,
                            fontWeight = FontWeight.W900,
                            letterSpacing = (-2).sp,
                            color = if (queueCount > 0) Accent else TextSecondary,
                        )
                        Text(
                            "SMS",
                            fontSize = 16.sp,
                            fontWeight = FontWeight.W700,
                            color = TextSecondary,
                            letterSpacing = (-0.3).sp,
                            modifier = Modifier.padding(bottom = 6.dp)
                        )
                    }

                    Box(
                        modifier = Modifier
                            .size(48.dp)
                            .clip(RoundedCornerShape(14.dp))
                            .background(if (queueCount > 0) AccentMuted else SurfaceLight),
                        contentAlignment = Alignment.Center,
                    ) {
                        BoltIcon(size = 22.dp, color = if (queueCount > 0) Accent else TextMuted)
                    }
                }

            }
        }
        if (queueCount > 0) {
            Spacer(Modifier.height(4.dp))
            HorizontalDivider(color = BorderSoft, thickness = 1.dp)
            Spacer(Modifier.height(8.dp))
            Row(
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(6.dp)
            ) {
                Box(
                    modifier = Modifier
                        .size(6.dp)
                        .clip(CircleShape)
                        .background(Accent.copy(alpha = dotAlpha))
                )
                Text(
                    "Обработка...",
                    fontSize = 12.sp,
                    fontWeight = FontWeight.W600,
                    color = TextSecondary
                )
            }
        }
    }
}

@Composable
internal fun StatusCard(content: @Composable ColumnScope.() -> Unit) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(16.dp))
            .background(Surface)
            .border(1.dp, BorderSoft, RoundedCornerShape(16.dp))
            .padding(horizontal = 20.dp, vertical = 12.dp),
        content = content,
    )
}

@Composable
internal fun ReadonlyToggle(on: Boolean) {
    Box(
        modifier = Modifier
            .width(48.dp)
            .height(28.dp)
            .clip(RoundedCornerShape(14.dp))
            .background(if (on) Accent else TextMuted.copy(alpha = 0.5f))
    ) {
        Box(
            modifier = Modifier
                .padding(3.dp)
                .size(22.dp)
                .align(if (on) Alignment.CenterEnd else Alignment.CenterStart)
                .clip(CircleShape)
                .background(if (on) Background else Surface)
        )
    }
}

// ─── Canvas Icons ─────────────────────────────────────────────────────────────

@Composable
internal fun RefreshIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        drawArc(
            color = color, startAngle = 210f, sweepAngle = 140f, useCenter = false,
            topLeft = Offset(3f * s, 3f * s), size = Size(18f * s, 18f * s),
            style = Stroke(width = 1.8f * s, cap = StrokeCap.Round)
        )
        val p1 = Path().apply {
            moveTo(20f * s, 4f * s); lineTo(20f * s, 9f * s); lineTo(15f * s, 9f * s)
        }
        drawPath(
            p1,
            color = color,
            style = Stroke(width = 1.8f * s, cap = StrokeCap.Round, join = StrokeJoin.Round)
        )
        drawArc(
            color = color, startAngle = 30f, sweepAngle = 140f, useCenter = false,
            topLeft = Offset(3f * s, 3f * s), size = Size(18f * s, 18f * s),
            style = Stroke(width = 1.8f * s, cap = StrokeCap.Round)
        )
        val p2 = Path().apply {
            moveTo(4f * s, 20f * s); lineTo(4f * s, 15f * s); lineTo(9f * s, 15f * s)
        }
        drawPath(
            p2,
            color = color,
            style = Stroke(width = 1.8f * s, cap = StrokeCap.Round, join = StrokeJoin.Round)
        )
    }
}

@Composable
internal fun PulseIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        val p = Path().apply {
            moveTo(3f * s, 12f * s); lineTo(7f * s, 12f * s); lineTo(10f * s, 3f * s)
            lineTo(14f * s, 21f * s); lineTo(17f * s, 12f * s); lineTo(21f * s, 12f * s)
        }
        drawPath(
            p,
            color = color,
            style = Stroke(width = 2f * s, cap = StrokeCap.Round, join = StrokeJoin.Round)
        )
    }
}

@Composable
internal fun BoltIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        val p = Path().apply {
            moveTo(13f * s, 2f * s); lineTo(4f * s, 14f * s); lineTo(11f * s, 14f * s)
            lineTo(10f * s, 22f * s); lineTo(20f * s, 9f * s); lineTo(13f * s, 9f * s); close()
        }
        drawPath(
            p,
            color = color,
            style = Stroke(width = 2f * s, cap = StrokeCap.Round, join = StrokeJoin.Round)
        )
    }
}

@Composable
internal fun ExternalLinkIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        val arrow = Path().apply {
            moveTo(14f * s, 4f * s); lineTo(20f * s, 4f * s); lineTo(
            20f * s,
            10f * s
        )
        }
        drawPath(
            arrow,
            color = color,
            style = Stroke(width = 1.8f * s, cap = StrokeCap.Round, join = StrokeJoin.Round)
        )
        val line = Path().apply { moveTo(20f * s, 4f * s); lineTo(11f * s, 13f * s) }
        drawPath(line, color = color, style = Stroke(width = 1.8f * s, cap = StrokeCap.Round))
        val box = Path().apply {
            moveTo(19f * s, 13f * s); lineTo(19f * s, 19f * s)
            cubicTo(19f * s, 19.6f * s, 18.6f * s, 20f * s, 18f * s, 20f * s)
            lineTo(6f * s, 20f * s)
            cubicTo(5.4f * s, 20f * s, 5f * s, 19.6f * s, 5f * s, 19f * s)
            lineTo(5f * s, 7f * s)
            cubicTo(5f * s, 6.4f * s, 5.4f * s, 6f * s, 6f * s, 6f * s)
            lineTo(11f * s, 6f * s)
        }
        drawPath(
            box,
            color = color,
            style = Stroke(width = 1.8f * s, cap = StrokeCap.Round, join = StrokeJoin.Round)
        )
    }
}

// ─── Preview ──────────────────────────────────────────────────────────────────

@Preview(showBackground = true, showSystemUi = true, name = "Home — Online · Queue 3")
@Composable
private fun PreviewHomeOnline() {
    SmsGatewayTheme {
        HomeScreenContent(
            state = MainStore.State(
                isConnected = true,
                isSendingEnabled = true,
                queueCount = 3,
                panelUrl = "https://myserver.com",
                serverUrl = "wss://myserver.com",
            )
        )
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "Home — Offline · Queue 0")
@Composable
private fun PreviewHomeOffline() {
    SmsGatewayTheme {
        HomeScreenContent(
            state = MainStore.State(
                isConnected = false,
                isSendingEnabled = false,
                queueCount = 0,
                serverUrl = "wss://myserver.com",
            )
        )
    }
}
