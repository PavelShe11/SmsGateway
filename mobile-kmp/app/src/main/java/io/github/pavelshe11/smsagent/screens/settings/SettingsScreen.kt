package io.github.pavelshe11.smsagent.screens.settings

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.LinkOff
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.ui.res.painterResource
import io.github.pavelshe11.smsagent.R
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import com.arkivanov.decompose.extensions.compose.subscribeAsState
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.runtime.getValue
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.store.GatewayState
import io.github.pavelshe11.smsagent.ui.compose.rememberOnResumeState
import io.github.pavelshe11.smsagent.screens.home.ScreenHeader
import io.github.pavelshe11.smsagent.ui.theme.*

@Composable
fun SettingsScreen(component: SettingsComponent) {
    val state by component.state.collectAsState()
    val confirmSlot by component.confirmSheet.subscribeAsState()
    val isDefaultSmsApp = component.rememberOnResumeState { ctx ->
        ctx.appGraph.smsPermissionChecker.isDefaultSmsApp()
    }

    SettingsScreenContent(
        state = state,
        urlDraft = state.urlDraft,
        urlError = state.urlError,
        onUnbind = component::showConfirmSheet,
        onUrlDraftChange = component::onUrlDraftChange,
        onSaveUrl = component::onSaveUrl,
        isDefaultSmsApp = isDefaultSmsApp,
        onSetAsDefaultSmsApp = component::showSettingsDefaultApp,
    )

    confirmSlot.child?.instance?.also { confirmComponent ->
        UnbindConfirmSheet(
            onCancel = confirmComponent.onDismiss,
            onConfirm = confirmComponent.onConfirm,
        )
    }
}

@Composable
internal fun SettingsScreenContent(
    state: GatewayState,
    urlDraft: String = "",
    urlError: String? = null,
    onUnbind: () -> Unit,
    onUrlDraftChange: (String) -> Unit,
    onSaveUrl: () -> Unit,
    isDefaultSmsApp: Boolean = false,
    onSetAsDefaultSmsApp: () -> Unit = {},
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(Background)
            .statusBarsPadding()
            .verticalScroll(rememberScrollState()),
    ) {
        ScreenHeader(superText = "агент", title = "Настройки")
        Column(
            modifier = Modifier.padding(horizontal = 20.dp),
            verticalArrangement = Arrangement.spacedBy(24.dp),
        ) {
            ServerSection(
                serverUrl = state.serverUrl ?: "",
                urlDraft = urlDraft,
                urlError = urlError,
                onUrlDraftChange = onUrlDraftChange,
                onSaveUrl = onSaveUrl,
            )
            DeviceSection(deviceName = state.deviceName, agentId = state.agentId, appVersion = state.appVersion)
            AnimatedVisibility(
                visible = !isDefaultSmsApp,
                enter = expandVertically(animationSpec = tween(300)) + fadeIn(animationSpec = tween(300)),
                exit = shrinkVertically(animationSpec = tween(300)) + fadeOut(animationSpec = tween(200)),
            ) {
                DefaultSmsSection(onSetAsDefault = onSetAsDefaultSmsApp)
            }
            UnbindSection(onConfirm = onUnbind)
            Spacer(Modifier.height(16.dp))
        }
        Spacer(Modifier.height(64.dp))
        Spacer(Modifier.windowInsetsBottomHeight(WindowInsets.navigationBars))
    }
}


@Composable
private fun ServerSection(
    serverUrl: String,
    urlDraft: String,
    urlError: String?,
    onUrlDraftChange: (String) -> Unit,
    onSaveUrl: () -> Unit,
) {
    val saved = urlDraft.trim() == serverUrl
    var focused by remember { mutableStateOf(false) }
    Column {
        SectionLabel("Сервер")
        SettingsCard {
            Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp)) {
                Text("Адрес сервера", fontSize = 12.sp, fontWeight = FontWeight.W700, color = TextSecondary)
                Spacer(Modifier.height(6.dp))
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(Background)
                        .border(1.5.dp, if (focused) Accent else Border, RoundedCornerShape(10.dp))
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                ) {
                    ServerIcon(size = 18.dp, color = if (focused) Accent else TextSecondary)
                    BasicTextField(
                        value = urlDraft,
                        onValueChange = onUrlDraftChange,
                        singleLine = true,
                        textStyle = TextStyle(
                            fontSize = 13.sp,
                            fontWeight = FontWeight.W600,
                            color = TextPrimary,
                            fontFamily = FontFamily.Monospace,
                        ),
                        cursorBrush = SolidColor(TextPrimary),
                        modifier = Modifier.weight(1f).onFocusChanged { focused = it.isFocused },
                    )
                }
                if (urlError != null) {
                    Text(
                        text = urlError,
                        fontSize = 12.sp,
                        color = Error,
                        modifier = Modifier.padding(top = 4.dp, start = 2.dp),
                    )
                }
            }
            HorizontalDivider(color = Border, thickness = 1.dp)
            Row(
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 12.dp).fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    if (saved) CheckIcon(size = 14.dp, color = Success)
                    Text(
                        text = if (saved) "Сохранено" else "Не сохранено",
                        fontSize = 12.sp,
                        fontWeight = FontWeight.W700,
                        color = if (saved) Success else TextSecondary,
                    )
                }
                val saveSource = remember { MutableInteractionSource() }
                val savePressed by saveSource.collectIsPressedAsState()
                val saveScale by animateFloatAsState(if (savePressed) 0.98f else 1f, tween(50), label = "save_scale")
                OutlinedButton(
                    onClick = onSaveUrl,
                    enabled = !saved,
                    interactionSource = saveSource,
                    modifier = Modifier.height(42.dp).graphicsLayer(scaleX = saveScale, scaleY = saveScale),
                    shape = RoundedCornerShape(10.dp),
                    border = BorderStroke(1.dp, if (saved) Border else Accent),
                    colors = ButtonDefaults.outlinedButtonColors(
                        contentColor = Accent,
                        disabledContentColor = TextMuted,
                    ),
                ) {
                    Text("Сохранить", fontSize = 13.sp, fontWeight = FontWeight.W700)
                }
            }
        }
        Text("URL api, к которому подключён агент.", fontSize = 12.sp, color = TextSecondary, lineHeight = 18.sp, modifier = Modifier.padding(top = 6.dp, start = 4.dp))
    }
}

@Composable
private fun DeviceSection(deviceName: String, agentId: String, appVersion: String) {
    Column {
        SectionLabel("Устройство")
        SettingsCard {
            SettingsRow(label = "Привязано как", value = deviceName)
            HorizontalDivider(color = Border, thickness = 1.dp)
            SettingsRow(label = "ID агента", value = agentId, mono = true)
            HorizontalDivider(color = Border, thickness = 1.dp)
            SettingsRow(label = "Версия приложения", value = appVersion)
        }
    }
}

@Composable
private fun DefaultSmsSection(onSetAsDefault: () -> Unit) {
    Column {
        SectionLabel("Апгрейд")
        SettingsCard {
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 14.dp),
                horizontalArrangement = Arrangement.spacedBy(14.dp),
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Box(
                    modifier = Modifier
                        .size(36.dp)
                        .clip(RoundedCornerShape(9.dp))
                        .background(SurfaceHi),
                    contentAlignment = Alignment.Center,
                ) {
                    Icon(
                        painter = painterResource(R.drawable.ic_star),
                        contentDescription = null,
                        tint = Accent,
                        modifier = Modifier.size(18.dp),
                    )
                }
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        "Не приложение по умолчанию",
                        fontSize = 15.sp,
                        fontWeight = FontWeight.W800,
                        color = TextPrimary,
                        letterSpacing = (-0.15).sp,
                    )
                    Text(
                        "Стабильнее фоновая работа и доставка",
                        fontSize = 12.sp,
                        color = TextSecondary,
                        fontWeight = FontWeight.W500,
                        lineHeight = 16.8.sp,
                        modifier = Modifier.padding(top = 3.dp),
                    )
                }
            }
            HorizontalDivider(color = Border, thickness = 1.dp)
            Box(modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp)) {
                OutlinedButton(
                    onClick = onSetAsDefault,
                    modifier = Modifier.fillMaxWidth().heightIn(min = 42.dp),
                    shape = RoundedCornerShape(10.dp),
                    border = BorderStroke(1.dp, Accent),
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = Accent),
                ) {
                    Icon(
                        painter = painterResource(R.drawable.ic_star),
                        contentDescription = null,
                        tint = Accent,
                        modifier = Modifier.size(15.dp),
                    )
                    Spacer(Modifier.width(8.dp))
                    Text(
                        "Сделать приложением по умолчанию",
                        fontSize = 13.sp,
                        fontWeight = FontWeight.W700,
                        textAlign = TextAlign.Center,
                        lineHeight = 17.sp,
                    )
                }
            }
        }
        Text(
            "Опциональный апгрейд. Можно включить в любой момент.",
            fontSize = 12.sp,
            color = TextSecondary,
            lineHeight = 18.sp,
            modifier = Modifier.padding(top = 6.dp, start = 4.dp),
        )
    }
}

@Composable
private fun UnbindSection(onConfirm: () -> Unit) {
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        val unbindSource = remember { MutableInteractionSource() }
        val unbindPressed by unbindSource.collectIsPressedAsState()
        val unbindScale by animateFloatAsState(if (unbindPressed) 0.98f else 1f, tween(50), label = "unbind_scale")
        OutlinedButton(
            onClick = onConfirm,
            interactionSource = unbindSource,
            modifier = Modifier.fillMaxWidth().height(52.dp).graphicsLayer(scaleX = unbindScale, scaleY = unbindScale),
            shape = RoundedCornerShape(10.dp),
            border = BorderStroke(1.dp, Error),
            colors = ButtonDefaults.outlinedButtonColors(contentColor = Error),
        ) {
            Icon(Icons.Filled.LinkOff, contentDescription = null, tint = Error, modifier = Modifier.size(18.dp))
            Spacer(Modifier.width(8.dp))
            Text("Отвязать устройство", fontSize = 15.sp, fontWeight = FontWeight.W700)
        }
        Spacer(Modifier.height(8.dp))
        Text("Устройство будет отвязано. Очередь SMS будет отменена.", fontSize = 12.sp, color = TextSecondary, textAlign = TextAlign.Center, lineHeight = 18.sp)
    }
}

@Composable
private fun SectionLabel(text: String) {
    Text(text.uppercase(), fontSize = 11.sp, fontWeight = FontWeight.W700, letterSpacing = 0.7.sp, color = TextSecondary, modifier = Modifier.padding(start = 4.dp, bottom = 10.dp))
}

@Composable
private fun SettingsCard(content: @Composable ColumnScope.() -> Unit) {
    Column(modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp)).background(Surface).border(1.dp, Border, RoundedCornerShape(16.dp)), content = content)
}

@Composable
private fun SettingsRow(label: String, value: String, mono: Boolean = false) {
    Row(modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 14.dp), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
        Text(label, fontSize = 14.sp, fontWeight = FontWeight.W600, color = TextSecondary)
        Text(value, fontSize = 14.sp, fontWeight = FontWeight.W700, color = TextPrimary, fontFamily = if (mono) FontFamily.Monospace else FontFamily.Default)
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun UnbindConfirmSheet(onCancel: () -> Unit, onConfirm: () -> Unit) {
    ModalBottomSheet(
        onDismissRequest = onCancel,
        containerColor = Surface,
        tonalElevation = 0.dp,
        shape = RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp),
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(24.dp)
                .navigationBarsPadding(),
        ) {
            Box(
                modifier = Modifier
                    .size(56.dp)
                    .clip(CircleShape)
                    .background(Error.copy(alpha = 0.12f)),
                contentAlignment = Alignment.Center,
            ) {
                Icon(Icons.Filled.LinkOff, contentDescription = null, tint = Error, modifier = Modifier.size(26.dp))
            }
            Spacer(Modifier.height(14.dp))
            Text(
                "Отвязать устройство?",
                fontSize = 22.sp,
                fontWeight = FontWeight.W800,
                letterSpacing = (-0.5).sp,
                color = TextPrimary,
            )
            Spacer(Modifier.height(8.dp))
            Text(
                "Устройство будет отвязано от аккаунта. Не отправленные SMS всё равно будут отправлены и синхронизированы с сервером",
                fontSize = 14.sp,
                color = TextSecondary,
                lineHeight = 22.sp,
            )
            Spacer(Modifier.height(20.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                val cancelSource = remember { MutableInteractionSource() }
                val cancelPressed by cancelSource.collectIsPressedAsState()
                val cancelScale by animateFloatAsState(if (cancelPressed) 0.98f else 1f, tween(50), label = "cancel_scale")
                OutlinedButton(
                    onClick = onCancel,
                    interactionSource = cancelSource,
                    modifier = Modifier.weight(1f).height(52.dp).graphicsLayer(scaleX = cancelScale, scaleY = cancelScale),
                    shape = RoundedCornerShape(10.dp),
                    border = BorderStroke(1.dp, Border),
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = TextPrimary),
                ) {
                    Text("Отмена", fontSize = 15.sp, fontWeight = FontWeight.W700)
                }
                val confirmSource = remember { MutableInteractionSource() }
                val confirmPressed by confirmSource.collectIsPressedAsState()
                val confirmScale by animateFloatAsState(if (confirmPressed) 0.98f else 1f, tween(50), label = "confirm_scale")
                OutlinedButton(
                    onClick = onConfirm,
                    interactionSource = confirmSource,
                    modifier = Modifier.weight(1f).height(52.dp).graphicsLayer(scaleX = confirmScale, scaleY = confirmScale),
                    shape = RoundedCornerShape(10.dp),
                    border = BorderStroke(1.dp, Error),
                    colors = ButtonDefaults.outlinedButtonColors(contentColor = Error),
                ) {
                    Text("Отвязать", fontSize = 15.sp, fontWeight = FontWeight.W700)
                }
            }
        }
    }
}

@Composable
internal fun ServerIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        drawRoundRect(color = color, topLeft = Offset(3f * s, 4f * s), size = Size(18f * s, 7f * s), cornerRadius = CornerRadius(2f * s), style = Stroke(width = 1.8f * s))
        drawRoundRect(color = color, topLeft = Offset(3f * s, 13f * s), size = Size(18f * s, 7f * s), cornerRadius = CornerRadius(2f * s), style = Stroke(width = 1.8f * s))
        drawCircle(color = color, radius = 1.2f * s, center = Offset(7f * s, 7.5f * s))
        drawCircle(color = color, radius = 1.2f * s, center = Offset(7f * s, 16.5f * s))
    }
}

@Composable
internal fun CheckIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        val path = Path().apply {
            moveTo(4f * s, 12f * s)
            lineTo(9f * s, 17f * s)
            lineTo(20f * s, 6f * s)
        }
        drawPath(path, color = color, style = Stroke(width = 2.2f * s, cap = StrokeCap.Round, join = StrokeJoin.Round))
    }
}

@Composable
internal fun LogoutIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        val door = Path().apply {
            moveTo(9f * s, 21f * s); lineTo(5f * s, 21f * s)
            cubicTo(4.4f * s, 21f * s, 4f * s, 20.6f * s, 4f * s, 20f * s)
            lineTo(4f * s, 4f * s)
            cubicTo(4f * s, 3.4f * s, 4.4f * s, 3f * s, 5f * s, 3f * s)
            lineTo(9f * s, 3f * s)
        }
        drawPath(door, color = color, style = Stroke(width = 1.8f * s, cap = StrokeCap.Round, join = StrokeJoin.Round))
        val arrow = Path().apply { moveTo(16f * s, 17f * s); lineTo(21f * s, 12f * s); lineTo(16f * s, 7f * s) }
        drawPath(arrow, color = color, style = Stroke(width = 1.8f * s, cap = StrokeCap.Round, join = StrokeJoin.Round))
        val line = Path().apply { moveTo(21f * s, 12f * s); lineTo(9f * s, 12f * s) }
        drawPath(line, color = color, style = Stroke(width = 1.8f * s, cap = StrokeCap.Round))
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "Settings Tab")
@Composable
private fun PreviewSettings() {
    SmsAgentTheme {
        SettingsScreenContent(
            state = GatewayState(),
            urlDraft = "",
            onUnbind = {},
            onUrlDraftChange = {},
            onSaveUrl = {},
            isDefaultSmsApp = false,
            onSetAsDefaultSmsApp = {},
        )
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "Settings — Confirm Sheet")
@Composable
private fun PreviewUnbindSheet() {
    SmsAgentTheme {
        Box(modifier = Modifier.fillMaxSize().background(Background)) {
            UnbindConfirmSheet(onCancel = {}, onConfirm = {})
        }
    }
}
