package io.github.pavelshe11.mobile_kmp.ui.screens

import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.tooling.preview.Preview
import androidx.core.content.ContextCompat
import io.github.pavelshe11.mobile_kmp.decompose.BindComponent
import io.github.pavelshe11.mobile_kmp.store.BindStore
import io.github.pavelshe11.mobile_kmp.ui.theme.*

private enum class BindMethod { Paste, Qr }

@Composable
fun BindScreen(component: BindComponent) {
    val state by component.state.collectAsState()
    BindScreenContent(state = state, onIntent = component::onIntent)
}

@Composable
private fun BindScreenContent(
    state: BindStore.State,
    onIntent: (BindStore.Intent) -> Unit,
) {
    var method by remember { mutableStateOf(BindMethod.Paste) }
    var link by remember { mutableStateOf("") }
    val context = LocalContext.current
    var cameraGranted by remember {
        mutableStateOf(
            ContextCompat.checkSelfPermission(context, Manifest.permission.CAMERA)
                == PackageManager.PERMISSION_GRANTED
        )
    }
    val permissionLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { granted -> cameraGranted = granted }

    if (state.error != null) {
        AlertDialog(
            onDismissRequest = { onIntent(BindStore.Intent.ClearError) },
            title = { Text("Ошибка") },
            text = { Text(state.error!!) },
            confirmButton = {
                TextButton(onClick = { onIntent(BindStore.Intent.ClearError) }) { Text("OK") }
            },
            containerColor = Surface,
            titleContentColor = TextPrimary,
            textContentColor = TextSecondary,
        )
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(Background)
            .systemBarsPadding()
    ) {
        Column(
            modifier = Modifier
                .padding(horizontal = 24.dp)
                .padding(top = 32.dp, bottom = 16.dp)
        ) {
            Box(
                modifier = Modifier
                    .size(56.dp)
                    .clip(RoundedCornerShape(16.dp))
                    .background(Surface)
                    .border(1.dp, Border, RoundedCornerShape(16.dp)),
                contentAlignment = Alignment.Center,
            ) {
                PlugIcon(size = 26.dp, color = Accent)
            }

            Spacer(Modifier.height(16.dp))

            Text(
                text = "SMS GATEWAY",
                fontSize = 11.sp,
                fontWeight = FontWeight.W700,
                letterSpacing = 1.2.sp,
                color = TextSecondary,
            )
            Spacer(Modifier.height(4.dp))
            Text(
                text = "Подключить\nустройство",
                fontSize = 28.sp,
                fontWeight = FontWeight.W900,
                lineHeight = 32.sp,
                letterSpacing = (-0.8).sp,
                color = TextPrimary,
            )
            Spacer(Modifier.height(8.dp))
            Text(
                text = "Откройте веб-панель, нажмите ",
                fontSize = 13.sp,
                color = TextSecondary,
                lineHeight = 20.sp,
            )
            Text(
                text = "\"Connect device\"",
                fontSize = 13.sp,
                fontWeight = FontWeight.W700,
                color = TextPrimary,
                lineHeight = 20.sp,
            )
            Text(
                text = " и используйте ссылку или QR-код.",
                fontSize = 13.sp,
                color = TextSecondary,
                lineHeight = 20.sp,
            )
        }

        Row(
            modifier = Modifier
                .padding(horizontal = 24.dp)
                .clip(RoundedCornerShape(14.dp))
                .background(Surface)
                .border(1.dp, BorderSoft, RoundedCornerShape(14.dp))
                .padding(4.dp),
        ) {
            BindMethod.entries.forEach { m ->
                val active = method == m
                val bgColor by animateColorAsState(
                    if (active) Accent else Color.Transparent,
                    animationSpec = tween(150),
                    label = "tab_bg",
                )
                val textColor by animateColorAsState(
                    if (active) Background else TextSecondary,
                    animationSpec = tween(150),
                    label = "tab_text",
                )
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .height(40.dp)
                        .clip(RoundedCornerShape(10.dp))
                        .background(bgColor)
                        .clickable { method = m },
                    contentAlignment = Alignment.Center,
                ) {
                    Text(
                        text = if (m == BindMethod.Paste) "Вставить ссылку" else "Сканировать QR",
                        fontSize = 13.sp,
                        fontWeight = FontWeight.W700,
                        color = textColor,
                    )
                }
            }
        }

        Spacer(Modifier.height(16.dp))

        Box(
            modifier = Modifier
                .weight(1f)
                .padding(horizontal = 24.dp),
        ) {
            when (method) {
                BindMethod.Paste -> LinkInputField(
                    value = link,
                    onValueChange = { link = it },
                    enabled = !state.isLoading,
                )
                BindMethod.Qr -> {
                    Box(
                        modifier = Modifier.fillMaxWidth(),
                        contentAlignment = Alignment.Center,
                    ) {
                        Column(horizontalAlignment = Alignment.CenterHorizontally) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(220.dp)
                                    .clip(RoundedCornerShape(20.dp))
                                    .background(Color(0xFF010B1A))
                                    .border(1.5.dp, Border, RoundedCornerShape(20.dp)),
                                contentAlignment = Alignment.Center,
                            ) {
                                if (cameraGranted) {
                                    QrScannerView(
                                        modifier = Modifier.fillMaxSize(),
                                        scanKey = state.isLoading,
                                        onQrDetected = { url -> onIntent(BindStore.Intent.Bind(url)) },
                                    )
                                } else {
                                    Text("QR", fontSize = 40.sp, color = Accent.copy(alpha = 0.35f))
                                }
                            }
                            Spacer(Modifier.height(12.dp))
                            Text(
                                "Наведите камеру на QR-код из веб-панели",
                                fontSize = 12.sp,
                                color = TextMuted,
                                textAlign = TextAlign.Center,
                                lineHeight = 20.sp,
                            )
                        }
                    }
                }
            }
        }

        Column(
            modifier = Modifier
                .padding(horizontal = 24.dp)
                .padding(bottom = 36.dp, top = 16.dp),
        ) {
            when (method) {
                BindMethod.Paste -> {
                    val canConnect = link.trim().length > 10
                    Button(
                        onClick = { onIntent(BindStore.Intent.Bind(link)) },
                        enabled = canConnect && !state.isLoading,
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(56.dp),
                        shape = CircleShape,
                        colors = ButtonDefaults.buttonColors(
                            containerColor = Accent,
                            contentColor = Background,
                            disabledContainerColor = Accent.copy(alpha = 0.4f),
                            disabledContentColor = Background.copy(alpha = 0.4f),
                        ),
                    ) {
                        if (state.isLoading) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(20.dp),
                                color = Background,
                                strokeWidth = 2.dp,
                            )
                        } else {
                            Text(
                                "Подключить  →",
                                fontSize = 16.sp,
                                fontWeight = FontWeight.W700,
                                letterSpacing = (-0.2).sp,
                            )
                        }
                    }
                }
                BindMethod.Qr -> {
                    if (!cameraGranted) {
                        OutlinedButton(
                            onClick = { permissionLauncher.launch(Manifest.permission.CAMERA) },
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(56.dp),
                            shape = CircleShape,
                            border = androidx.compose.foundation.BorderStroke(1.5.dp, Accent),
                            colors = ButtonDefaults.outlinedButtonColors(contentColor = Accent),
                        ) {
                            Text(
                                "Разрешить доступ к камере",
                                fontSize = 16.sp,
                                fontWeight = FontWeight.W700,
                            )
                        }
                    } else if (state.isLoading) {
                        Button(
                            onClick = {},
                            enabled = false,
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(56.dp),
                            shape = CircleShape,
                            colors = ButtonDefaults.buttonColors(
                                disabledContainerColor = Accent.copy(alpha = 0.4f),
                                disabledContentColor = Background.copy(alpha = 0.4f),
                            ),
                        ) {
                            CircularProgressIndicator(
                                modifier = Modifier.size(20.dp),
                                color = Background,
                                strokeWidth = 2.dp,
                            )
                        }
                    }
                }
            }

        }
    }
}

@Composable
private fun LinkInputField(
    value: String,
    onValueChange: (String) -> Unit,
    enabled: Boolean,
) {
    var focused by remember { mutableStateOf(false) }
    val borderColor by animateColorAsState(
        if (focused) Accent else Border,
        animationSpec = tween(150),
        label = "input_border",
    )

    Column {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(14.dp))
                .background(Surface)
                .border(1.5.dp, borderColor, RoundedCornerShape(14.dp))
                .padding(horizontal = 14.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            ChainLinkIcon(
                size = 18.dp,
                color = if (focused) Accent else TextMuted,
            )
            Spacer(Modifier.width(10.dp))
            BasicTextField(
                value = value,
                onValueChange = onValueChange,
                enabled = enabled,
                modifier = Modifier
                    .weight(1f)
                    .height(36.dp)
                    .onFocusChanged { focused = it.isFocused },
                textStyle = LocalTextStyle.current.copy(
                    fontSize = 13.sp,
                    fontWeight = FontWeight.W600,
                    color = TextPrimary,
                ),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
                singleLine = true,
                decorationBox = { inner ->
                    Box(contentAlignment = Alignment.CenterStart) {
                        if (value.isEmpty()) {
                            Text(
                                "https://connect.example.com/…",
                                fontSize = 13.sp,
                                color = TextMuted,
                            )
                        }
                        inner()
                    }
                },
            )
        }

        Spacer(Modifier.height(8.dp))
        Row(
            verticalAlignment = Alignment.CenterVertically,
            modifier = Modifier.padding(start = 2.dp),
        ) {
            Box(
                modifier = Modifier
                    .size(4.dp)
                    .clip(CircleShape)
                    .background(TextMuted),
            )
            Spacer(Modifier.width(6.dp))
            Text(
                "Скопируйте ссылку из модального окна веб-панели",
                fontSize = 12.sp,
                color = TextMuted,
                lineHeight = 20.sp,
            )
        }
    }
}

@Composable
private fun QrStubArea() {
    Box(
        modifier = Modifier.fillMaxWidth(),
        contentAlignment = Alignment.Center,
    ) {
        Column(horizontalAlignment = Alignment.CenterHorizontally) {
            Box(
                modifier = Modifier
                    .fillMaxWidth()
                    .height(220.dp)
                    .clip(RoundedCornerShape(20.dp))
                    .background(Color(0xFF010B1A))
                    .border(1.5.dp, Border, RoundedCornerShape(20.dp)),
                contentAlignment = Alignment.Center,
            ) {
                Text("QR", fontSize = 40.sp, color = Accent.copy(alpha = 0.35f))
            }
            Spacer(Modifier.height(12.dp))
            Text(
                "Наведите камеру на QR-код из веб-панели",
                fontSize = 12.sp,
                color = TextMuted,
                textAlign = TextAlign.Center,
                lineHeight = 20.sp,
            )
        }
    }
}

@Composable
private fun PlugIcon(size: androidx.compose.ui.unit.Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val sc = size.toPx() / 24f
        val pw = maxOf(2f, 2f * sc)
        drawRect(color = color, topLeft = androidx.compose.ui.geometry.Offset(9f * sc, 0f), size = androidx.compose.ui.geometry.Size(pw, 7f * sc))
        drawRect(color = color, topLeft = androidx.compose.ui.geometry.Offset(14f * sc, 0f), size = androidx.compose.ui.geometry.Size(pw, 7f * sc))
        drawRoundRect(color = color, topLeft = androidx.compose.ui.geometry.Offset(4f * sc, 6f * sc), size = androidx.compose.ui.geometry.Size(16f * sc, 11f * sc), cornerRadius = androidx.compose.ui.geometry.CornerRadius(4f * sc), style = androidx.compose.ui.graphics.drawscope.Stroke(width = pw))
        drawRect(color = color, topLeft = androidx.compose.ui.geometry.Offset(11f * sc, 16f * sc), size = androidx.compose.ui.geometry.Size(pw, 6f * sc))
    }
}

@Composable
private fun ChainLinkIcon(size: androidx.compose.ui.unit.Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val sc = size.toPx() / 18f
        val lW = 10f * sc
        val lH = 7f * sc
        val bW = maxOf(1f, 1.8f * sc)
        val totalW = 15f * sc  // 5 + 10
        val ox = (this.size.width - totalW) / 2f
        val oy = (this.size.height - lH) / 2f
        drawRoundRect(color = color, topLeft = androidx.compose.ui.geometry.Offset(ox, oy), size = androidx.compose.ui.geometry.Size(lW, lH), cornerRadius = androidx.compose.ui.geometry.CornerRadius(lH / 2), style = androidx.compose.ui.graphics.drawscope.Stroke(width = bW))
        drawRoundRect(color = color, topLeft = androidx.compose.ui.geometry.Offset(ox + 5f * sc, oy), size = androidx.compose.ui.geometry.Size(lW, lH), cornerRadius = androidx.compose.ui.geometry.CornerRadius(lH / 2), style = androidx.compose.ui.graphics.drawscope.Stroke(width = bW))
    }
}

@Preview(showBackground = true, showSystemUi = true)
@Composable
private fun BindScreenPreview() {
    SmsGatewayTheme {
        BindScreenContent(
            state = BindStore.State(),
            onIntent = {},
        )
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "BindScreen — Loading")
@Composable
private fun BindScreenLoadingPreview() {
    SmsGatewayTheme {
        BindScreenContent(
            state = BindStore.State(isLoading = true),
            onIntent = {},
        )
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "BindScreen — Error")
@Composable
private fun BindScreenErrorPreview() {
    SmsGatewayTheme {
        BindScreenContent(
            state = BindStore.State(error = "Не удалось подключить устройство"),
            onIntent = {},
        )
    }
}
