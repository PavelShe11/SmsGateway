package io.github.pavelshe11.smsagent.screens.home

import android.content.Intent
import androidx.compose.animation.Crossfade
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.animateContentSize
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.OpenInNew
import androidx.compose.material.icons.outlined.Sms
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material.icons.rounded.ArrowDownward
import androidx.compose.material.icons.rounded.ArrowUpward
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.PlayArrow
import androidx.compose.material.icons.rounded.Stop
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.OutlinedIconButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.VerticalDivider
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.core.net.toUri
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.data.PendingIncomingSms
import io.github.pavelshe11.smsagent.store.QueueStatus
import io.github.pavelshe11.smsagent.store.GatewayState
import io.github.pavelshe11.smsagent.ui.compose.AgentScreen
import io.github.pavelshe11.smsagent.ui.compose.GhostButton
import io.github.pavelshe11.smsagent.ui.compose.IconTile
import io.github.pavelshe11.smsagent.ui.compose.ToneOutlinedButton
import io.github.pavelshe11.smsagent.ui.compose.rememberOnResumeState
import io.github.pavelshe11.smsagent.ui.theme.SmsAgentTheme
import io.github.pavelshe11.smsagent.ui.theme.extendedColors
import io.github.pavelshe11.smsagent.ui.theme.muted

@Composable
fun HomeScreen(component: HomeComponent) {
    val state by component.state.collectAsState()
    val context = LocalContext.current
    val riskAccepted by component.isRiskAccepted.collectAsState()

    val smsGranted = component.rememberOnResumeState { ctx -> ctx.appGraph.smsPermissionChecker.isSmsGranted() }
    val phoneGranted = component.rememberOnResumeState { ctx -> ctx.appGraph.smsPermissionChecker.isPhoneGranted() }
    val notifGranted = component.rememberOnResumeState { ctx -> ctx.appGraph.smsPermissionChecker.isNotificationsGranted() }
    val backgroundAllowed = component.rememberOnResumeState {
        it.appGraph.smsPermissionChecker.isBackgroundOperationAllowed()
    }

    val mandatoryGranted = riskAccepted && smsGranted
    val allGranted = mandatoryGranted && phoneGranted && notifGranted && backgroundAllowed

    HomeScreenContent(
        state = state,
        mandatoryGranted = mandatoryGranted,
        allGranted = allGranted,
        backgroundAllowed = backgroundAllowed,
        onShowPermissions = component.onShowPermissions,
        onOpenControlPanel = {
            val url = state.panelUrl
            if (url.isNotEmpty()) context.startActivity(Intent(Intent.ACTION_VIEW, url.toUri()))
        },
        onToggleConnection = component::onToggleConnection,
        onOpenOutgoingQueue = component.onShowOutgoingQueue,
        onOpenIncomingQueue = component.onShowIncomingQueue,
    )
}

@Composable
internal fun HomeScreenContent(
    state: GatewayState,
    mandatoryGranted: Boolean = true,
    allGranted: Boolean = true,
    backgroundAllowed: Boolean = true,
    onShowPermissions: () -> Unit = {},
    onOpenControlPanel: () -> Unit = {},
    onToggleConnection: () -> Unit = {},
    onOpenOutgoingQueue: () -> Unit = {},
    onOpenIncomingQueue: () -> Unit = {},
) {
    AgentScreen(eyebrow = stringResource(R.string.agent_eyebrow), title = stringResource(R.string.home_title)) {
        ConnectionCard(
            isConnected = state.isConnected,
            connectionRequested = state.connectionRequested,
            serverUrl = state.serverUrl,
            onToggleConnection = onToggleConnection,
            mandatoryGranted = mandatoryGranted,
            allGranted = allGranted,
            backgroundAllowed = backgroundAllowed,
            onShowPermissions = onShowPermissions,
        )
        SendingCard(isSendingEnabled = state.isSendingEnabled)
        QueueCard(
            outgoingCount = state.queueCount,
            incomingCount = state.incomingQueue.size,
            status = state.queueStatus,
            onOpenOutgoing = onOpenOutgoingQueue,
            onOpenIncoming = onOpenIncomingQueue,
        )
        GhostButton(
            onClick = onOpenControlPanel,
            enabled = state.panelUrl.isNotEmpty(),
            modifier = Modifier.fillMaxWidth().padding(top = 6.dp),
        ) {
            Text(stringResource(R.string.home_open_dashboard))
            Spacer(Modifier.width(8.dp))
            Icon(Icons.AutoMirrored.Rounded.OpenInNew, contentDescription = null, modifier = Modifier.size(18.dp))
        }
    }
}

@Composable
private fun ConnectionCard(
    isConnected: Boolean,
    connectionRequested: Boolean,
    serverUrl: String?,
    onToggleConnection: () -> Unit,
    mandatoryGranted: Boolean,
    allGranted: Boolean,
    backgroundAllowed: Boolean,
    onShowPermissions: () -> Unit,
) {
    val isConnecting = connectionRequested && !isConnected
    ConnectionFrame(isConnecting = isConnecting) {
        Column {
            Text(
                stringResource(R.string.home_connection_title),
                style = MaterialTheme.typography.labelSmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                modifier = Modifier.padding(horizontal = 16.dp, vertical = 14.dp),
            )
            HorizontalDivider()
            Row(
                modifier = Modifier.fillMaxWidth().padding(16.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                ConnectionStatus(
                    isConnected = isConnected,
                    isConnecting = isConnecting,
                    serverUrl = serverUrl,
                    modifier = Modifier.weight(1f),
                )
                PowerButton(
                    isOnline = isConnected,
                    isConnecting = isConnecting,
                    onClick = onToggleConnection,
                    enabled = mandatoryGranted,
                )
            }
            if (!allGranted) {
                HorizontalDivider()
                PermissionWarning(
                    mandatoryGranted = mandatoryGranted,
                    backgroundAllowed = backgroundAllowed,
                    onShowPermissions = onShowPermissions,
                )
            }
        }
    }
}

/** Рамка — подложка на 1dp шире содержимого: пока идёт подключение, по ней бежит градиент. */
@Composable
private fun ConnectionFrame(isConnecting: Boolean, content: @Composable () -> Unit) {
    val colors = MaterialTheme.colorScheme
    Box(
        modifier = Modifier
            .fillMaxWidth()
            .clip(MaterialTheme.shapes.medium)
            .background(colors.outlineVariant),
    ) {
        if (isConnecting) {
            // rememberInfiniteTransition тикает на каждый vsync-фрейм, пока жив — гейтим condition'ом,
            // чтобы не крутить анимацию (и не гонять рекомпозицию) когда она не видна (§ANR CPU).
            val angle by rememberInfiniteTransition(label = "gradient").animateFloat(
                initialValue = 0f,
                targetValue = 360f,
                animationSpec = infiniteRepeatable(tween(1100, easing = LinearEasing)),
                label = "angle",
            )
            val accent = colors.primary
            Box(
                modifier = Modifier
                    .matchParentSize()
                    .drawBehind {
                        val r = maxOf(size.width, size.height)
                        val gradient = Brush.sweepGradient(
                            0.00f to Color.Transparent,
                            0.25f to accent,
                            0.50f to Color.Transparent,
                            1.00f to Color.Transparent,
                        )
                        rotate(angle, pivot = center) { drawCircle(brush = gradient, radius = r) }
                        rotate(angle + 180f, pivot = center) { drawCircle(brush = gradient, radius = r) }
                    },
            )
        }

        Surface(
            modifier = Modifier.padding(1.dp).fillMaxWidth(),
            shape = RoundedCornerShape(11.dp),
            color = colors.surface,
            content = content,
        )
    }
}

@Composable
private fun ConnectionStatus(
    isConnected: Boolean,
    isConnecting: Boolean,
    serverUrl: String?,
    modifier: Modifier = Modifier,
) {
    val colors = MaterialTheme.colorScheme
    val statusText = when {
        isConnected -> stringResource(R.string.home_online)
        isConnecting -> stringResource(R.string.home_connecting)
        else -> stringResource(R.string.home_offline)
    }
    val dotColor = when {
        isConnected -> MaterialTheme.extendedColors.success
        isConnecting -> colors.primary
        else -> MaterialTheme.extendedColors.offline
    }
    Column(modifier = modifier) {
        Row(
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(11.dp),
        ) {
            val dotAlpha = if (isConnecting) {
                val a by rememberInfiniteTransition(label = "dot").animateFloat(
                    initialValue = 1f,
                    targetValue = 0.2f,
                    animationSpec = infiniteRepeatable(tween(1000, easing = LinearEasing), RepeatMode.Reverse),
                    label = "dot_alpha",
                )
                a
            } else 1f
            Box(Modifier.size(10.dp).background(dotColor.copy(alpha = dotAlpha), CircleShape))
            Text(
                statusText,
                style = MaterialTheme.typography.displaySmall,
                color = if (isConnected) colors.onSurface else colors.onSurfaceVariant,
            )
        }
        if (!serverUrl.isNullOrEmpty()) {
            Text(
                serverUrl,
                style = MaterialTheme.typography.bodySmall,
                fontFamily = FontFamily.Monospace,
                fontWeight = FontWeight.W600,
                color = colors.muted,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.padding(top = 11.dp),
            )
        }
    }
}

/** Нет обязательных разрешений — красным, не хватает необязательных — жёлтым. */
@Composable
private fun PermissionWarning(
    mandatoryGranted: Boolean,
    backgroundAllowed: Boolean,
    onShowPermissions: () -> Unit,
) {
    val headline = when {
        !mandatoryGranted -> stringResource(R.string.permissions_missing_required)
        !backgroundAllowed -> stringResource(R.string.permissions_background_restricted)
        else -> stringResource(R.string.permissions_missing_optional)
    }
    val description = when {
        !mandatoryGranted -> stringResource(R.string.permissions_missing_required_description)
        !backgroundAllowed -> stringResource(R.string.permissions_background_restricted_description)
        else -> stringResource(R.string.permissions_missing_optional_description)
    }
    val colors = MaterialTheme.colorScheme
    val tone = if (mandatoryGranted) MaterialTheme.extendedColors.warning else colors.error
    Column(
        modifier = Modifier.padding(horizontal = 16.dp, vertical = 13.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Row(horizontalArrangement = Arrangement.spacedBy(9.dp), verticalAlignment = Alignment.Top) {
            Icon(Icons.Outlined.WarningAmber, contentDescription = null, tint = tone, modifier = Modifier.size(16.dp))
            Text(
                buildAnnotatedString {
                    withStyle(SpanStyle(color = tone, fontWeight = FontWeight.W800)) {
                        append(headline)
                    }
                    withStyle(SpanStyle(color = colors.onSurfaceVariant)) {
                        append(description)
                    }
                },
                style = MaterialTheme.typography.bodySmall,
                fontWeight = FontWeight.W600,
            )
        }
        ToneOutlinedButton(
            onClick = onShowPermissions,
            tone = tone,
            compact = true,
            modifier = Modifier.fillMaxWidth(),
        ) { Text(stringResource(R.string.permissions_setup_action)) }
    }
}

@Composable
private fun PowerButton(isOnline: Boolean, isConnecting: Boolean, onClick: () -> Unit, enabled: Boolean) {
    val colors = MaterialTheme.colorScheme
    val showStop = isOnline || isConnecting
    val borderColor = when {
        !enabled || isOnline -> colors.outlineVariant
        isConnecting -> colors.primary.copy(alpha = 0.32f)
        else -> colors.onSurface
    }
    OutlinedIconButton(
        onClick = onClick,
        enabled = enabled,
        modifier = Modifier.size(62.dp),
        border = BorderStroke(1.dp, borderColor),
        colors = IconButtonDefaults.outlinedIconButtonColors(
            contentColor = if (isOnline) colors.onSurfaceVariant else colors.onSurface,
        ),
    ) {
        Icon(
            imageVector = if (showStop) Icons.Rounded.Stop else Icons.Rounded.PlayArrow,
            contentDescription = if (showStop) stringResource(R.string.home_stop_agent) else stringResource(R.string.home_start_agent),
            modifier = Modifier.size(28.dp),
        )
    }
}

@Composable
private fun SendingCard(isSendingEnabled: Boolean) {
    val colors = MaterialTheme.colorScheme
    OutlinedCard {
        ListItem(
            leadingContent = {
                IconTile(Icons.Outlined.Sms, tint = if (isSendingEnabled) colors.primary else colors.muted)
            },
            overlineContent = { Text(stringResource(R.string.home_sending_title), style = MaterialTheme.typography.labelSmall) },
            headlineContent = {
                Text(
                    if (isSendingEnabled) stringResource(R.string.home_sending_enabled) else stringResource(R.string.home_sending_disabled),
                    style = MaterialTheme.typography.titleMedium,
                )
            },
            trailingContent = {
                // onCheckedChange = null — переключатель только показывает состояние (управляет панель),
                // но не выглядит выключенным, как с enabled = false.
                Switch(
                    checked = isSendingEnabled,
                    onCheckedChange = null,
                    thumbContent = if (isSendingEnabled) {
                        { Icon(Icons.Rounded.Check, contentDescription = null, modifier = Modifier.size(SwitchDefaults.IconSize)) }
                    } else null,
                    colors = SwitchDefaults.colors(
                        checkedThumbColor = colors.onSurface,
                        checkedIconColor = colors.primary,
                        uncheckedThumbColor = colors.muted,
                        uncheckedBorderColor = colors.muted,
                    ),
                )
            },
        )
        HorizontalDivider()
        Text(
            stringResource(R.string.home_sending_managed),
            style = MaterialTheme.typography.bodySmall,
            color = colors.muted,
            modifier = Modifier.padding(horizontal = 16.dp, vertical = 10.dp),
        )
    }
}

@Composable
private fun QueueCard(
    outgoingCount: Int,
    incomingCount: Int,
    status: QueueStatus,
    onOpenOutgoing: () -> Unit,
    onOpenIncoming: () -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    val targetColor = when (status) {
        QueueStatus.SYNCING -> colors.primary
        QueueStatus.OFFLINE, QueueStatus.RETRY, QueueStatus.SMS_PAUSED -> MaterialTheme.extendedColors.warning
        else -> colors.onSurfaceVariant
    }
    val statusColor by animateColorAsState(targetColor, tween(180), label = "queue_status_color")
    val dotAlpha = if (status.pulse) {
        val a by rememberInfiniteTransition(label = "pulse").animateFloat(
            initialValue = 1f, targetValue = 0.3f,
            animationSpec = infiniteRepeatable(tween(750, easing = LinearEasing), RepeatMode.Reverse),
            label = "dot_alpha",
        )
        a
    } else 1f
    OutlinedCard {
        Text(
            stringResource(R.string.home_queue_title),
            style = MaterialTheme.typography.labelSmall,
            color = colors.onSurfaceVariant,
            modifier = Modifier.padding(start = 16.dp, end = 16.dp, top = 13.dp, bottom = 12.dp),
        )
        // Два направления рядом, разделённые вертикальной линией (grid 1fr 1px 1fr в макете).
        Row(modifier = Modifier.fillMaxWidth().height(IntrinsicSize.Min)) {
            QueueTile(
                label = stringResource(R.string.queue_outgoing),
                count = outgoingCount,
                tint = colors.primary,
                icon = Icons.Rounded.ArrowUpward,
                onClick = onOpenOutgoing,
                modifier = Modifier.weight(1f),
            )
            VerticalDivider()
            QueueTile(
                label = stringResource(R.string.queue_incoming),
                count = incomingCount,
                tint = colors.tertiary,
                icon = Icons.Rounded.ArrowDownward,
                onClick = onOpenIncoming,
                modifier = Modifier.weight(1f),
            )
        }
        HorizontalDivider()
        Row(
            modifier = Modifier.fillMaxWidth().animateContentSize(tween(180)).padding(horizontal = 16.dp, vertical = 11.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(7.dp),
        ) {
            Box(Modifier.size(6.dp).background(statusColor.copy(alpha = dotAlpha), CircleShape))
            Crossfade(targetState = stringResource(status.labelRes), animationSpec = tween(180), label = "queue_status_text") { label ->
                Text(
                    label,
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.W600,
                    color = statusColor,
                )
            }
        }
    }
}

@Composable
private fun QueueTile(
    label: String,
    count: Int,
    tint: Color,
    icon: ImageVector,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = MaterialTheme.colorScheme
    Column(
        modifier = modifier
            .clickable(onClick = onClick)
            .padding(start = 14.dp, end = 14.dp, top = 10.dp, bottom = 14.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                Icon(
                    icon,
                    contentDescription = null,
                    tint = if (count > 0) tint else colors.muted,
                    modifier = Modifier.size(14.dp),
                )
                Text(label, style = MaterialTheme.typography.labelMedium, color = colors.onSurfaceVariant)
            }
            Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = colors.muted, modifier = Modifier.size(16.dp))
        }
        Row(verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
            Text(
                count.toString(),
                style = MaterialTheme.typography.displayLarge,
                color = if (count > 0) tint else colors.onSurfaceVariant,
            )
            Text(
                stringResource(R.string.permissions_sms_tab),
                style = MaterialTheme.typography.labelLarge,
                color = colors.onSurfaceVariant,
                modifier = Modifier.padding(bottom = 3.dp),
            )
        }
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "Home — Online · Queue 3")
@Composable
private fun PreviewHomeOnline() {
    SmsAgentTheme {
        HomeScreenContent(
            state = GatewayState(
                isConnected = true,
                isSendingEnabled = true,
                queueCount = 3,
                queueStatus = QueueStatus.WAITING,
                incomingQueue = listOf(
                    PendingIncomingSms("+7 962 004-11-90", "СТОП. Отписаться от рассылки"),
                    PendingIncomingSms("900", "Перевод 2 500 ₽ от ИВАН И."),
                ),
                panelUrl = "https://myserver.com",
                serverUrl = "wss://myserver.com",
            )
        )
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "Home — Offline · Queue 0")
@Composable
private fun PreviewHomeOffline() {
    SmsAgentTheme {
        HomeScreenContent(
            state = GatewayState(
                isConnected = false,
                isSendingEnabled = false,
                queueCount = 0,
                serverUrl = "wss://myserver.com",
            )
        )
    }
}
