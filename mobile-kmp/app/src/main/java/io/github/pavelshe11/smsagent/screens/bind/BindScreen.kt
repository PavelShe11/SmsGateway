package io.github.pavelshe11.smsagent.screens.bind

import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.systemBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowForward
import androidx.compose.material.icons.outlined.ErrorOutline
import androidx.compose.material.icons.outlined.Link
import androidx.compose.material.icons.outlined.Power
import androidx.compose.material.icons.outlined.QrCodeScanner
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.core.content.ContextCompat
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.store.BindStore
import io.github.pavelshe11.smsagent.store.UnbindPhase
import io.github.pavelshe11.smsagent.ui.compose.CtaButton
import io.github.pavelshe11.smsagent.ui.compose.IconTile
import io.github.pavelshe11.smsagent.ui.compose.ToneOutlinedButton
import io.github.pavelshe11.smsagent.ui.compose.UnbindSnackbarHost
import io.github.pavelshe11.smsagent.ui.compose.rememberOnResumeState
import io.github.pavelshe11.smsagent.ui.theme.SmsAgentTheme
import io.github.pavelshe11.smsagent.ui.theme.muted

@Composable
fun BindScreen(component: BindComponent) {
    val state by component.state.collectAsState()
    val riskAccepted by component.isRiskAccepted.collectAsState()
    val smsGranted = component.rememberOnResumeState { ctx -> ctx.appGraph.smsPermissionChecker.isSmsGranted() }
    val unbindPhase by component.unbindPhase.collectAsState()
    val mandatoryGranted = riskAccepted && smsGranted
    var pendingBind by remember { mutableStateOf(false) }

    LaunchedEffect(riskAccepted, smsGranted) {
        if (pendingBind && mandatoryGranted && !state.isLoading) {
            pendingBind = false
            component.onIntent(BindStore.Intent.Bind(state.link))
        }
    }

    Box(modifier = Modifier.fillMaxSize()) {
        BindScreenContent(
            state = state,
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
        // Нав-бара здесь нет, так что снекбар садится прямо над системными кнопками.
        UnbindSnackbarHost(
            phase = unbindPhase,
            visible = unbindPhase == UnbindPhase.DETACHED,
            modifier = Modifier.align(Alignment.BottomCenter).navigationBarsPadding(),
        )
    }
}

@Composable
private fun BindScreenContent(
    state: BindStore.State,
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
    // Камера объявлена необязательной (required=false): без неё QR недоступен, остаётся ссылка.
    val hasCamera = remember { context.packageManager.hasSystemFeature(PackageManager.FEATURE_CAMERA_ANY) }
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
        ErrorDialog(message = state.error!!, onDismiss = { onIntent(BindStore.Intent.ClearError) })
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .background(MaterialTheme.colorScheme.background)
            .systemBarsPadding()
    ) {
        BindHeader()

        if (hasCamera) {
            MethodSwitch(
                mode = state.mode,
                onSelect = { onIntent(BindStore.Intent.SetMode(it)) },
                modifier = Modifier.padding(horizontal = 24.dp),
            )
            Spacer(Modifier.height(16.dp))
        }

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
                BindStore.BindMethod.Qr -> QrScannerCard(
                    cameraGranted = cameraGranted,
                    scanKey = state.isLoading || state.error != null,
                    onQrDetected = { url -> onIntent(BindStore.Intent.QrDetected(url)) },
                    active = pagerState.settledPage == page,
                )
            }
        }

        BindFooter(
            state = state,
            cameraGranted = cameraGranted,
            onConnectClick = onConnectClick,
            onRequestCamera = { permissionLauncher.launch(Manifest.permission.CAMERA) },
        )
    }
}

@Composable
private fun ErrorDialog(message: String, onDismiss: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        icon = { Icon(Icons.Outlined.ErrorOutline, contentDescription = null, tint = MaterialTheme.colorScheme.error) },
        title = { Text(stringResource(R.string.bind_error_title)) },
        text = { Text(message) },
        confirmButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.action_ok)) } },
    )
}

@Composable
private fun BindHeader() {
    val colors = MaterialTheme.colorScheme
    Column(
        modifier = Modifier
            .padding(horizontal = 24.dp)
            .padding(top = 32.dp, bottom = 16.dp)
    ) {
        IconTile(Icons.Outlined.Power, tint = colors.primary, large = true)

        Text(
            text = stringResource(R.string.bind_brand),
            style = MaterialTheme.typography.labelSmall,
            letterSpacing = 0.1.em,
            color = colors.onSurfaceVariant,
            modifier = Modifier.padding(top = 16.dp),
        )
        Text(
            text = stringResource(R.string.bind_title),
            style = MaterialTheme.typography.headlineLarge,
            modifier = Modifier.padding(top = 4.dp),
        )
        val action = stringResource(R.string.bind_instructions_action)
        val instructions = stringResource(R.string.bind_instructions, action)
        val actionStart = instructions.indexOf(action)
        Text(
            text = buildAnnotatedString {
                append(instructions)
                addStyle(SpanStyle(color = colors.onSurfaceVariant), 0, length)
                if (actionStart >= 0) {
                    addStyle(
                        SpanStyle(fontWeight = FontWeight.W700, color = colors.onSurface),
                        actionStart,
                        actionStart + action.length,
                    )
                }
            },
            style = MaterialTheme.typography.bodyMedium,
            modifier = Modifier.padding(top = 8.dp),
        )
    }
}

@Composable
private fun MethodSwitch(
    mode: BindStore.BindMethod,
    onSelect: (BindStore.BindMethod) -> Unit,
    modifier: Modifier = Modifier,
) {
    val methods = BindStore.BindMethod.entries
    SingleChoiceSegmentedButtonRow(modifier = modifier.fillMaxWidth()) {
        methods.forEachIndexed { index, method ->
            SegmentedButton(
                selected = mode == method,
                onClick = { onSelect(method) },
                shape = SegmentedButtonDefaults.itemShape(index, methods.size, MaterialTheme.shapes.small),
                colors = SegmentedButtonDefaults.colors(inactiveContentColor = MaterialTheme.colorScheme.onSurfaceVariant),
                icon = {
                    SegmentedButtonDefaults.Icon(active = mode == method, activeContent = {
                        Icon(
                            if (method == BindStore.BindMethod.Paste) Icons.Outlined.Link else Icons.Outlined.QrCodeScanner,
                            contentDescription = null,
                            modifier = Modifier.size(SegmentedButtonDefaults.IconSize),
                        )
                    })
                },
            ) {
                Text(if (method == BindStore.BindMethod.Paste) stringResource(R.string.bind_method_paste) else stringResource(R.string.bind_method_scan))
            }
        }
    }
}

@Composable
private fun QrScannerCard(
    cameraGranted: Boolean,
    scanKey: Boolean,
    onQrDetected: (String) -> Unit,
    active: Boolean,
) {
    val colors = MaterialTheme.colorScheme
    Column(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 24.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .height(220.dp)
                .clip(MaterialTheme.shapes.large)
                .background(Color.Black)
                .border(1.dp, colors.outlineVariant, MaterialTheme.shapes.large),
            contentAlignment = Alignment.Center,
        ) {
            if (cameraGranted) {
                QrScannerView(
                    modifier = Modifier.fillMaxSize(),
                    scanKey = scanKey,
                    active = active,
                    onQrDetected = onQrDetected,
                )
                ViewfinderMarks(color = colors.primary)
            } else {
                Icon(
                    Icons.Outlined.QrCodeScanner,
                    contentDescription = null,
                    tint = colors.muted,
                    modifier = Modifier.size(56.dp),
                )
            }
        }
        Text(
            stringResource(R.string.bind_scan_hint),
            style = MaterialTheme.typography.bodySmall,
            color = colors.muted,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(top = 12.dp),
        )
    }
}

/** Угловые маркеры и линия сканирования поверх превью камеры (видоискатель макета). */
@Composable
private fun ViewfinderMarks(color: Color, modifier: Modifier = Modifier) {
    Canvas(modifier = modifier.fillMaxSize().padding(14.dp)) {
        val arm = 18.dp.toPx()
        val width = 2.dp.toPx()
        fun corner(x: Float, y: Float, dx: Float, dy: Float) {
            drawLine(color, Offset(x, y), Offset(x + dx * arm, y), width, StrokeCap.Round)
            drawLine(color, Offset(x, y), Offset(x, y + dy * arm), width, StrokeCap.Round)
        }
        corner(0f, 0f, 1f, 1f)
        corner(size.width, 0f, -1f, 1f)
        corner(0f, size.height, 1f, -1f)
        corner(size.width, size.height, -1f, -1f)
        drawLine(
            color.copy(alpha = 0.85f),
            Offset(size.width * 0.08f, size.height * 0.48f),
            Offset(size.width * 0.92f, size.height * 0.48f),
            width,
        )
    }
}

@Composable
private fun BindFooter(
    state: BindStore.State,
    cameraGranted: Boolean,
    onConnectClick: (link: String) -> Unit,
    onRequestCamera: () -> Unit,
) {
    Column(
        modifier = Modifier
            .padding(horizontal = 24.dp)
            .padding(bottom = 36.dp, top = 16.dp),
    ) {
        when (state.mode) {
            BindStore.BindMethod.Paste -> ConnectButton(
                enabled = state.link.trim().length > 10 && !state.isLoading,
                isLoading = state.isLoading,
                onClick = { onConnectClick(state.link) },
            )
            BindStore.BindMethod.Qr -> when {
                !cameraGranted -> ToneOutlinedButton(
                    onClick = onRequestCamera,
                    tone = MaterialTheme.colorScheme.primary,
                    modifier = Modifier.fillMaxWidth(),
                ) { Text(stringResource(R.string.bind_camera_permission)) }
                state.isLoading -> ConnectButton(enabled = false, isLoading = true, onClick = {})
                else -> Unit
            }
        }
    }
}

@Composable
private fun ConnectButton(enabled: Boolean, isLoading: Boolean, onClick: () -> Unit) {
    CtaButton(onClick = onClick, enabled = enabled, modifier = Modifier.fillMaxWidth()) {
        if (isLoading) {
            CircularProgressIndicator(
                modifier = Modifier.size(20.dp),
                color = LocalContentColor.current,
                strokeWidth = 2.dp,
            )
        } else {
            Text(stringResource(R.string.bind_connect))
            if (enabled) {
                Spacer(Modifier.width(8.dp))
                Icon(Icons.AutoMirrored.Rounded.ArrowForward, contentDescription = null, modifier = Modifier.size(18.dp))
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
    val colors = MaterialTheme.colorScheme
    Column {
        OutlinedTextField(
            value = value,
            onValueChange = onValueChange,
            enabled = enabled,
            modifier = Modifier.fillMaxWidth(),
            placeholder = { Text("https://connect.example.com/…") },
            leadingIcon = { Icon(Icons.Outlined.Link, contentDescription = null) },
            textStyle = MaterialTheme.typography.bodyMedium.copy(fontWeight = FontWeight.W600),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri),
            singleLine = true,
            shape = MaterialTheme.shapes.medium,
            colors = OutlinedTextFieldDefaults.colors(
                focusedContainerColor = colors.surface,
                unfocusedContainerColor = colors.surface,
                disabledContainerColor = colors.surface,
                unfocusedBorderColor = colors.outlineVariant,
            ),
        )

        Row(
            modifier = Modifier.padding(start = 2.dp, top = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Box(Modifier.size(4.dp).background(colors.muted, CircleShape))
            Spacer(Modifier.width(6.dp))
            Text(
                stringResource(R.string.bind_link_hint),
                style = MaterialTheme.typography.bodySmall,
                color = colors.muted,
            )
        }
    }
}

@Preview(showBackground = true, showSystemUi = true)
@Composable
private fun BindScreenPreview() {
    SmsAgentTheme {
        BindScreenContent(
            state = BindStore.State(),
            onIntent = {},
        )
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "BindScreen — Loading")
@Composable
private fun BindScreenLoadingPreview() {
    SmsAgentTheme {
        BindScreenContent(
            state = BindStore.State(isLoading = true),
            onIntent = {},
        )
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "BindScreen — Error")
@Composable
private fun BindScreenErrorPreview() {
    SmsAgentTheme {
        BindScreenContent(
            state = BindStore.State(error = stringResource(R.string.bind_error_generic)),
            onIntent = {},
        )
    }
}
