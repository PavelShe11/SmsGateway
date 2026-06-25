package io.github.pavelshe11.mobile_kmp.ui.screens

import android.content.Intent
import android.net.Uri
import androidx.compose.animation.core.*
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.ui.graphics.graphicsLayer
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
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pavelshe11.mobile_kmp.data.SmsActivityItem
import io.github.pavelshe11.mobile_kmp.decompose.HomeComponent
import io.github.pavelshe11.mobile_kmp.store.MainStore
import io.github.pavelshe11.mobile_kmp.ui.theme.*

@Composable
fun HomeScreen(component: HomeComponent) {
    val state by component.state.collectAsState()
    val recentActivity by component.recentActivity.collectAsState()
    val context = LocalContext.current
    LaunchedEffect(component) {
        component.openUrlEvent.collect { url ->
            context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url)))
        }
    }
    HomeScreenContent(
        state = state,
        recentActivity = recentActivity,
        onOpenControlPanel = { component.onIntent(MainStore.Intent.OpenControlPanel) },
        onToggleConnection = component::onToggleConnection,
    )
}

@Composable
internal fun HomeScreenContent(
    state: MainStore.State,
    recentActivity: List<SmsActivityItem> = emptyList(),
    onOpenControlPanel: () -> Unit = {},
    onToggleConnection: () -> Unit = {},
) {
    var queueSheetVisible by remember { mutableStateOf(false) }
    Box(modifier = Modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .background(Background)
                .statusBarsPadding()
                .verticalScroll(rememberScrollState()),
        ) {
            ScreenHeader(superText = "агент", title = "Главная")
            Column(
                modifier = Modifier.padding(horizontal = 20.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                ConnectionCard(
                    isConnected = state.isConnected,
                    connectionRequested = state.connectionRequested,
                    serverUrl = state.serverUrl,
                    onToggleConnection = onToggleConnection,
                )
                SendingCard(isSendingEnabled = state.isSendingEnabled)
                QueueCard(
                    queueCount = state.queueCount,
                    onClick = { queueSheetVisible = true },
                )
                Spacer(Modifier.height(8.dp))
                val panelBtnSource = remember { MutableInteractionSource() }
                val panelBtnPressed by panelBtnSource.collectIsPressedAsState()
                val panelBtnScale by animateFloatAsState(
                    targetValue = if (panelBtnPressed) 0.98f else 1f,
                    animationSpec = tween(50),
                    label = "btn_scale",
                )
                Button(
                    onClick = onOpenControlPanel,
                    enabled = state.panelUrl.isNotEmpty(),
                    interactionSource = panelBtnSource,
                    modifier = Modifier
                        .fillMaxWidth()
                        .height(52.dp)
                        .graphicsLayer(scaleX = panelBtnScale, scaleY = panelBtnScale),
                    shape = RoundedCornerShape(10.dp),
                    colors = ButtonDefaults.buttonColors(
                        containerColor = Surface,
                        contentColor = TextPrimary,
                        disabledContainerColor = Surface,
                        disabledContentColor = TextMuted,
                    ),
                    border = BorderStroke(1.dp, Border),
                ) {
                    Text(
                        "Открыть панель управления",
                        fontSize = 15.sp,
                        fontWeight = FontWeight.W700,
                        letterSpacing = (-0.15).sp,
                    )
                    Spacer(Modifier.width(8.dp))
                    ExternalLinkIcon(size = 18.dp, color = if (state.panelUrl.isNotEmpty()) TextPrimary else TextMuted)
                }
                Spacer(Modifier.height(8.dp))
            }
        }
        if (queueSheetVisible) {
            QueueSheet(
                items = recentActivity,
                onClose = { queueSheetVisible = false },
            )
        }
    }
}

@Composable
private fun ConnectionCard(
    isConnected: Boolean,
    connectionRequested: Boolean,
    serverUrl: String,
    onToggleConnection: () -> Unit,
) {
    val isConnecting = connectionRequested && !isConnected

    val angle by rememberInfiniteTransition(label = "gradient").animateFloat(
        initialValue = 0f,
        targetValue = 360f,
        animationSpec = infiniteRepeatable(tween(1100, easing = LinearEasing)),
        label = "angle",
    )

    val cornerDp = 12.dp
    val strokeWidthDp = 1.5.dp
    val statusText = when {
        isConnected -> "Online"
        isConnecting -> "Подключение"
        else -> "Offline"
    }
    val dotColor = when {
        isConnected -> Success
        isConnecting -> Accent
        else -> Offline
    }
    val dotPulse = isConnecting

    Box(
        modifier = Modifier
            .fillMaxWidth()
            .drawBehind {
                val corner = cornerDp.toPx()
                val sw = strokeWidthDp.toPx()
                val half = sw / 2f
                if (isConnecting) {
                    rotate(angle, pivot = center) {
                        drawRoundRect(
                            brush = Brush.sweepGradient(
                                listOf(
                                    Color.Transparent,
                                    Color.Transparent,
                                    Accent,
                                    Accent,
                                    Color.Transparent,
                                )
                            ),
                            topLeft = Offset(half, half),
                            size = Size(size.width - sw, size.height - sw),
                            cornerRadius = CornerRadius(corner),
                            style = Stroke(width = sw),
                        )
                    }
                } else {
                    drawRoundRect(
                        color = Border,
                        topLeft = Offset(half, half),
                        size = Size(size.width - sw, size.height - sw),
                        cornerRadius = CornerRadius(corner),
                        style = Stroke(width = sw),
                    )
                }
            }
            .padding(strokeWidthDp)
            .clip(RoundedCornerShape(cornerDp - 1.dp))
            .background(Surface),
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 14.dp),
        ) {
            Text(
                "СОЕДИНЕНИЕ",
                fontSize = 11.sp,
                fontWeight = FontWeight.W700,
                letterSpacing = 0.06.sp,
                color = TextSecondary,
            )
        }
        HorizontalDivider(color = BorderSoft, thickness = 1.dp, modifier = Modifier.padding(top = 42.dp))

        Row(
            modifier = Modifier
                .padding(top = 43.dp)
                .fillMaxWidth()
                .padding(horizontal = 16.dp, vertical = 16.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(11.dp),
                ) {
                    val dotAlpha by rememberInfiniteTransition(label = "dot").animateFloat(
                        initialValue = 1f,
                        targetValue = 0.2f,
                        animationSpec = if (dotPulse) infiniteRepeatable(tween(1000, easing = LinearEasing), RepeatMode.Reverse)
                        else infiniteRepeatable(tween(1)),
                        label = "dot_alpha",
                    )
                    Box(
                        modifier = Modifier
                            .size(10.dp)
                            .clip(CircleShape)
                            .background(dotColor.copy(alpha = if (dotPulse) dotAlpha else 1f))
                    )
                    Text(
                        statusText,
                        fontSize = 28.sp,
                        fontWeight = FontWeight.W900,
                        letterSpacing = (-0.03 * 28).sp,
                        color = if (isConnected) TextPrimary else TextSecondary,
                    )
                }
                if (serverUrl.isNotEmpty()) {
                    Text(
                        serverUrl,
                        fontSize = 12.sp,
                        fontFamily = FontFamily.Monospace,
                        fontWeight = FontWeight.W600,
                        color = TextMuted,
                        letterSpacing = 0.01.sp,
                        modifier = Modifier.padding(top = 11.dp),
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }
            }
            PowerButton(
                isOnline = isConnected,
                isConnecting = isConnecting,
                onClick = onToggleConnection,
            )
        }
    }
}

@Composable
private fun PowerButton(isOnline: Boolean, isConnecting: Boolean, onClick: () -> Unit) {
    val iconColor = if (isOnline) TextSecondary else TextPrimary
    val borderColor = when {
        isOnline -> Border
        isConnecting -> Accent.copy(alpha = 0.32f)
        else -> TextPrimary
    }
    val showStop = isOnline || isConnecting

    OutlinedButton(
        onClick = onClick,
        modifier = Modifier.size(62.dp),
        shape = CircleShape,
        border = BorderStroke(1.dp, borderColor),
        colors = ButtonDefaults.outlinedButtonColors(
            containerColor = Color.Transparent,
            contentColor = iconColor,
        ),
        contentPadding = PaddingValues(0.dp),
    ) {
        if (showStop) {
            StopIcon(size = 28.dp, color = iconColor)
        } else {
            PlayIcon(size = 28.dp, color = iconColor)
        }
    }
}

@Composable
private fun SendingCard(isSendingEnabled: Boolean) {
    val iconBg = if (isSendingEnabled) AccentMuted else SurfaceHi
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
private fun QueueCard(queueCount: Int, onClick: () -> Unit) {
    val infiniteTransition = rememberInfiniteTransition(label = "pulse")
    val dotAlpha by infiniteTransition.animateFloat(
        initialValue = 1f, targetValue = 0.3f,
        animationSpec = infiniteRepeatable(tween(750, easing = LinearEasing), RepeatMode.Reverse),
        label = "dot_alpha",
    )
    StatusCard(modifier = Modifier.clickable(onClick = onClick)) {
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
                            .background(if (queueCount > 0) AccentMuted else SurfaceHi),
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
internal fun StatusCard(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(16.dp))
            .background(Surface)
            .border(1.dp, BorderSoft, RoundedCornerShape(16.dp))
            .then(modifier)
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

@Composable
internal fun ScreenHeader(superText: String, title: String) {
    Column(modifier = Modifier.padding(start = 22.dp, end = 22.dp, top = 8.dp, bottom = 14.dp)) {
        Text(
            text = superText,
            fontSize = 11.sp,
            fontStyle = FontStyle.Italic,
            fontWeight = FontWeight.W500,
            letterSpacing = 0.04.sp,
            color = TextMuted,
            modifier = Modifier.padding(bottom = 3.dp),
        )
        Text(
            text = title,
            fontSize = 26.sp,
            fontWeight = FontWeight.W900,
            letterSpacing = (-0.78).sp,
            lineHeight = 28.6.sp,
            color = TextPrimary,
        )
    }
}

// ─── Canvas Icons ─────────────────────────────────────────────────────────────

@Composable
internal fun StopIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        drawRoundRect(
            color = color,
            topLeft = Offset(7f * s, 7f * s),
            size = Size(10f * s, 10f * s),
            cornerRadius = CornerRadius(2.5f * s),
        )
    }
}

@Composable
internal fun PlayIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        val path = Path().apply {
            moveTo(8f * s, 5.5f * s)
            lineTo(8f * s, 18.5f * s)
            lineTo(19f * s, 12f * s)
            close()
        }
        drawPath(path, color = color)
    }
}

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
