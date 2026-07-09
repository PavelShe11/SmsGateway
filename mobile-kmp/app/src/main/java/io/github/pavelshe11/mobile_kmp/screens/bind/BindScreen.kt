package io.github.pavelshe11.mobile_kmp.screens.bind

import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Link
import androidx.compose.ui.layout.layout
import kotlin.math.roundToInt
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
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.Dp
import androidx.core.content.ContextCompat
import io.github.pavelshe11.mobile_kmp.store.BindStore
import io.github.pavelshe11.mobile_kmp.ui.compose.rememberOnResumeState
import io.github.pavelshe11.mobile_kmp.ui.theme.*

@Composable
fun BindScreen(component: BindComponent) {
    val state by component.state.collectAsState()
    val riskAccepted by component.isRiskAccepted.collectAsState()
    val smsGranted = component.rememberOnResumeState { ctx ->
        ContextCompat.checkSelfPermission(ctx, Manifest.permission.SEND_SMS) == PackageManager.PERMISSION_GRANTED
    }
    val mandatoryGranted = riskAccepted && smsGranted
    var pendingBind by remember { mutableStateOf(false) }

    LaunchedEffect(riskAccepted, smsGranted) {
        if (pendingBind && mandatoryGranted && !state.isLoading) {
            pendingBind = false
            component.onIntent(BindStore.Intent.Bind(state.link))
        }
    }

    BindScreenContent(
        state = state,
        mandatoryGranted = mandatoryGranted,
        onIntent = component::onIntent,
        onConnectClick = { link ->
            if (mandatoryGranted) {
                component.onIntent(BindStore.Intent.Bind(link))
            } else {
                pendingBind = true
                component.onShowPermissions()
            }
        },
    )
}

@Composable
private fun BindScreenContent(
    state: BindStore.State,
    mandatoryGranted: Boolean = true,
    onIntent: (BindStore.Intent) -> Unit,
    onConnectClick: (link: String) -> Unit = { onIntent(BindStore.Intent.Bind(it)) },
) {
    val pagerState = rememberPagerState(pageCount = { BindStore.BindMethod.entries.size })
    val keyboardController = LocalSoftwareKeyboardController.current

    LaunchedEffect(state.mode) {
        val page = BindStore.BindMethod.entries.indexOf(state.mode)
        if (pagerState.currentPage != page) pagerState.animateScrollToPage(page)
        if (state.mode == BindStore.BindMethod.Qr) keyboardController?.hide()
    }
    LaunchedEffect(pagerState.currentPage) {
        val newMode = BindStore.BindMethod.entries[pagerState.currentPage]
        if (newMode != state.mode) onIntent(BindStore.Intent.SetMode(newMode))
    }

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
                text = buildAnnotatedString {
                    withStyle(SpanStyle(color = TextSecondary)) {
                        append("Откройте веб-панель, нажмите ")
                    }
                    withStyle(SpanStyle(fontWeight = FontWeight.W700, color = TextPrimary)) {
                        append("\"Connect device\"")
                    }
                    withStyle(SpanStyle(color = TextSecondary)) {
                        append(" и используйте ссылку или QR-код.")
                    }
                },
                fontSize = 13.sp,
                lineHeight = 20.sp,
            )
        }

        val pillOffset = pagerState.currentPage + pagerState.currentPageOffsetFraction

        Box(
            modifier = Modifier
                .padding(horizontal = 24.dp)
                .fillMaxWidth()
                .clip(RoundedCornerShape(14.dp))
                .background(Surface)
                .border(1.dp, BorderSoft, RoundedCornerShape(14.dp))
                .padding(4.dp),
        ) {
            Box(
                modifier = Modifier
                    .height(40.dp)
                    .layout { measurable, constraints ->
                        val tabWidth = constraints.maxWidth / BindStore.BindMethod.entries.size
                        val placeable = measurable.measure(
                            constraints.copy(minWidth = tabWidth, maxWidth = tabWidth)
                        )
                        layout(constraints.maxWidth, placeable.height) {
                            placeable.placeRelative((tabWidth * pillOffset).roundToInt(), 0)
                        }
                    }
                    .clip(RoundedCornerShape(10.dp))
                    .background(SurfaceHi)
                    .border(1.dp, Border, RoundedCornerShape(10.dp)),
            )

            Row(modifier = Modifier.fillMaxWidth()) {
                BindStore.BindMethod.entries.forEach { m ->
                    val active = state.mode == m
                    val textColor by animateColorAsState(
                        if (active) TextPrimary else TextSecondary,
                        animationSpec = tween(150),
                        label = "tab_text",
                    )
                    Box(
                        modifier = Modifier
                            .weight(1f)
                            .height(40.dp)
                            .clickable { onIntent(BindStore.Intent.SetMode(m)) },
                        contentAlignment = Alignment.Center,
                    ) {
                        Text(
                            text = if (m == BindStore.BindMethod.Paste) "Вставить ссылку" else "Сканировать QR",
                            fontSize = 13.sp,
                            fontWeight = FontWeight.W700,
                            color = textColor,
                        )
                    }
                }
            }
        }

        Spacer(Modifier.height(16.dp))

        HorizontalPager(
            state = pagerState,
            modifier = Modifier.weight(1f),
            userScrollEnabled = false,
            verticalAlignment = Alignment.Top,
        ) { page ->
            when (BindStore.BindMethod.entries[page]) {
                BindStore.BindMethod.Paste -> Box(modifier = Modifier.padding(horizontal = 24.dp)) {
                    LinkInputField(
                        value = state.link,
                        onValueChange = { onIntent(BindStore.Intent.SetLink(it)) },
                        enabled = !state.isLoading,
                    )
                }
                BindStore.BindMethod.Qr -> {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 24.dp),
                        contentAlignment = Alignment.Center,
                    ) {
                        Column(horizontalAlignment = Alignment.CenterHorizontally) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(220.dp)
                                    .border(1.5.dp, Border, RoundedCornerShape(20.dp))
                                    .clip(RoundedCornerShape(20.dp))
                                    .background(Color.Black),
                                contentAlignment = Alignment.Center,
                            ) {
                                if (cameraGranted) {
                                    QrScannerView(
                                        modifier = Modifier.fillMaxSize(),
                                        scanKey = state.isLoading || state.error != null,
                                        onQrDetected = { url -> onIntent(BindStore.Intent.QrDetected(url)) },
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
            when (state.mode) {
                BindStore.BindMethod.Paste -> {
                    val canConnect = state.link.trim().length > 10
                    val interactionSource = remember { MutableInteractionSource() }
                    val pressed by interactionSource.collectIsPressedAsState()
                    val scale by animateFloatAsState(
                        targetValue = if (pressed) 0.98f else 1f,
                        animationSpec = tween(50),
                        label = "btn_scale",
                    )
                    Button(
                        onClick = { onConnectClick(state.link) },
                        enabled = canConnect && !state.isLoading,
                        interactionSource = interactionSource,
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(52.dp)
                            .graphicsLayer(scaleX = scale, scaleY = scale),
                        shape = RoundedCornerShape(10.dp),
                        colors = ButtonDefaults.buttonColors(
                            containerColor = TextPrimary,
                            contentColor = Background,
                            disabledContainerColor = TextPrimary.copy(alpha = 0.35f),
                            disabledContentColor = Background.copy(alpha = 0.35f),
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
                                "Подключить",
                                fontSize = 15.sp,
                                fontWeight = FontWeight.W700,
                                letterSpacing = (-0.15).sp,
                            )
                        }
                    }
                }
                BindStore.BindMethod.Qr -> {
                    if (!cameraGranted) {
                        val interactionSource = remember { MutableInteractionSource() }
                        val pressed by interactionSource.collectIsPressedAsState()
                        val scale by animateFloatAsState(
                            targetValue = if (pressed) 0.98f else 1f,
                            animationSpec = tween(50),
                            label = "btn_scale",
                        )
                        OutlinedButton(
                            onClick = { permissionLauncher.launch(Manifest.permission.CAMERA) },
                            interactionSource = interactionSource,
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(52.dp)
                                .graphicsLayer(scaleX = scale, scaleY = scale),
                            shape = RoundedCornerShape(10.dp),
                            border = BorderStroke(1.dp, Accent),
                            colors = ButtonDefaults.outlinedButtonColors(contentColor = Accent),
                        ) {
                            Text(
                                "Разрешить доступ к камере",
                                fontSize = 15.sp,
                                fontWeight = FontWeight.W700,
                                letterSpacing = (-0.15).sp,
                            )
                        }
                    } else if (state.isLoading) {
                        Button(
                            onClick = {},
                            enabled = false,
                            modifier = Modifier
                                .fillMaxWidth()
                                .height(52.dp),
                            shape = RoundedCornerShape(10.dp),
                            colors = ButtonDefaults.buttonColors(
                                disabledContainerColor = TextPrimary.copy(alpha = 0.35f),
                                disabledContentColor = Background.copy(alpha = 0.35f),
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
            Icon(
                imageVector = Icons.Default.Link,
                contentDescription = null,
                tint = TextMuted,
                modifier = Modifier.size(18.dp),
            )
            Spacer(Modifier.width(10.dp))
            BasicTextField(
                value = value,
                onValueChange = onValueChange,
                enabled = enabled,
                cursorBrush = SolidColor(TextPrimary),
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
private fun PlugIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val sc = size.toPx() / 24f
        val pw = maxOf(2f, 2f * sc)
        drawRect(color = color, topLeft = Offset(9f * sc, 0f), size = Size(pw, 7f * sc))
        drawRect(color = color, topLeft = Offset(14f * sc, 0f), size = Size(pw, 7f * sc))
        drawRoundRect(color = color, topLeft = Offset(4f * sc, 6f * sc), size = Size(16f * sc, 11f * sc), cornerRadius = CornerRadius(4f * sc), style = Stroke(width = pw))
        drawRect(color = color, topLeft = Offset(11f * sc, 16f * sc), size = Size(pw, 6f * sc))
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
