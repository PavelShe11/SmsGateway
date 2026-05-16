package io.github.pavelshe11.mobile_kmp.ui.screens

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pavelshe11.mobile_kmp.decompose.SettingsComponent
import io.github.pavelshe11.mobile_kmp.store.SettingsStore
import io.github.pavelshe11.mobile_kmp.ui.theme.*

@Composable
fun SettingsScreen(component: SettingsComponent) {
    val state by component.state.collectAsState()
    SettingsScreenContent(
        state = state,
        onUnbind = { component.onIntent(SettingsStore.Intent.Unbind) },
    )
}

@Composable
internal fun SettingsScreenContent(
    state: SettingsStore.State,
    onUnbind: () -> Unit,
) {
    var showConfirm by remember { mutableStateOf(false) }
    Box(modifier = Modifier.fillMaxSize()) {
        Column(
            modifier = Modifier.fillMaxSize().background(Background).statusBarsPadding().verticalScroll(rememberScrollState()),
        ) {
            Text("Настройки", fontSize = 28.sp, fontWeight = FontWeight.W900, letterSpacing = (-0.6).sp, color = TextPrimary, modifier = Modifier.padding(horizontal = 24.dp, vertical = 16.dp))
            Column(modifier = Modifier.padding(horizontal = 20.dp), verticalArrangement = Arrangement.spacedBy(24.dp)) {
                ServerSection(serverUrl = state.serverUrl)
                DeviceSection(deviceName = state.deviceName, appVersion = state.appVersion)
                UnbindSection(onConfirm = { showConfirm = true })
                Spacer(Modifier.height(16.dp))
            }
        }
        if (showConfirm) {
            UnbindConfirmSheet(onCancel = { showConfirm = false }, onConfirm = { showConfirm = false; onUnbind() })
        }
    }
}

@Composable
private fun ServerSection(serverUrl: String) {
    Column {
        SectionLabel("Сервер")
        SettingsCard {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp), modifier = Modifier.padding(16.dp)) {
                ServerIcon(size = 18.dp, color = TextSecondary)
                Text(serverUrl, fontSize = 14.sp, fontWeight = FontWeight.W600, color = TextPrimary, letterSpacing = (-0.2).sp)
            }
        }
        Text("URL веб-панели, к которой подключён агент.", fontSize = 12.sp, color = TextSecondary, lineHeight = 18.sp, modifier = Modifier.padding(top = 6.dp, start = 4.dp))
    }
}

@Composable
private fun DeviceSection(deviceName: String, appVersion: String) {
    Column {
        SectionLabel("Устройство")
        SettingsCard {
            SettingsRow(label = "Привязано как", value = deviceName)
            HorizontalDivider(color = BorderSoft, thickness = 1.dp)
            SettingsRow(label = "Версия", value = appVersion)
        }
    }
}

@Composable
private fun UnbindSection(onConfirm: () -> Unit) {
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        OutlinedButton(
            onClick = onConfirm,
            modifier = Modifier.fillMaxWidth().height(56.dp),
            shape = CircleShape,
            border = androidx.compose.foundation.BorderStroke(1.5.dp, Error),
            colors = ButtonDefaults.outlinedButtonColors(contentColor = Error),
        ) {
            LogoutIcon(size = 18.dp, color = Error)
            Spacer(Modifier.width(8.dp))
            Text("Отвязать устройство", fontSize = 16.sp, fontWeight = FontWeight.W700)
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
    Column(modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(16.dp)).background(Surface).border(1.dp, BorderSoft, RoundedCornerShape(16.dp)), content = content)
}

@Composable
private fun SettingsRow(label: String, value: String) {
    Row(modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 14.dp), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
        Text(label, fontSize = 14.sp, fontWeight = FontWeight.W600, color = TextSecondary)
        Text(value, fontSize = 14.sp, fontWeight = FontWeight.W700, color = TextPrimary)
    }
}

@Composable
private fun UnbindConfirmSheet(onCancel: () -> Unit, onConfirm: () -> Unit) {
    Box(
        modifier = Modifier.fillMaxSize().background(Color.Black.copy(alpha = 0.6f)).clickable(onClick = onCancel),
        contentAlignment = Alignment.BottomCenter,
    ) {
        Column(
            modifier = Modifier.fillMaxWidth().clip(RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp)).background(Surface).border(1.dp, Border, RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp)).clickable(enabled = false) {}.padding(24.dp).navigationBarsPadding(),
        ) {
            Box(modifier = Modifier.width(40.dp).height(4.dp).clip(CircleShape).background(Border).align(Alignment.CenterHorizontally))
            Spacer(Modifier.height(18.dp))
            Box(modifier = Modifier.size(56.dp).clip(CircleShape).background(Error.copy(alpha = 0.12f)), contentAlignment = Alignment.Center) {
                LogoutIcon(size = 26.dp, color = Error)
            }
            Spacer(Modifier.height(14.dp))
            Text("Отвязать устройство?", fontSize = 22.sp, fontWeight = FontWeight.W800, letterSpacing = (-0.5).sp, color = TextPrimary)
            Spacer(Modifier.height(8.dp))
            Text("Устройство будет отвязано от веб-панели. Незаконченные SMS не будут отправлены.", fontSize = 14.sp, color = TextSecondary, lineHeight = 22.sp)
            Spacer(Modifier.height(20.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedButton(onClick = onCancel, modifier = Modifier.weight(1f).height(56.dp), shape = CircleShape, border = androidx.compose.foundation.BorderStroke(1.dp, Border), colors = ButtonDefaults.outlinedButtonColors(contentColor = TextPrimary)) {
                    Text("Отмена", fontSize = 16.sp, fontWeight = FontWeight.W700)
                }
                OutlinedButton(onClick = onConfirm, modifier = Modifier.weight(1f).height(56.dp), shape = CircleShape, border = androidx.compose.foundation.BorderStroke(1.5.dp, Error), colors = ButtonDefaults.outlinedButtonColors(contentColor = Error)) {
                    Text("Отвязать", fontSize = 16.sp, fontWeight = FontWeight.W700)
                }
            }
        }
    }
}

// ─── Canvas Icons ─────────────────────────────────────────────────────────────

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

// ─── Preview ──────────────────────────────────────────────────────────────────

@Preview(showBackground = true, showSystemUi = true, name = "Settings Tab")
@Composable
private fun PreviewSettings() {
    SmsGatewayTheme {
        SettingsScreenContent(state = SettingsStore.State(), onUnbind = {})
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "Settings — Confirm Sheet")
@Composable
private fun PreviewUnbindSheet() {
    SmsGatewayTheme {
        Box(modifier = Modifier.fillMaxSize().background(Background)) {
            UnbindConfirmSheet(onCancel = {}, onConfirm = {})
        }
    }
}
