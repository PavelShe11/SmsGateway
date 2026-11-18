package io.github.pavelshe11.smsagent.screens.permissions

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.ui.compose.CtaButton
import io.github.pavelshe11.smsagent.ui.compose.IconTile
import io.github.pavelshe11.smsagent.ui.compose.StatusPill
import io.github.pavelshe11.smsagent.ui.compose.ToneOutlinedButton
import io.github.pavelshe11.smsagent.ui.theme.extendedColors
import io.github.pavelshe11.smsagent.ui.theme.muted

enum class PermissionStatus { Idle, Granted, Denied, Blocked }

/** Каркас страницы мастера: плитка с иконкой, капс-метка, заголовок и содержимое. */
@Composable
internal fun PermPage(
    icon: ImageVector,
    tag: String?,
    title: String,
    tone: Color = MaterialTheme.colorScheme.primary,
    content: @Composable ColumnScope.() -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 22.dp, vertical = 4.dp),
    ) {
        IconTile(icon, tint = tone, large = true)

        Spacer(Modifier.height(18.dp))

        if (tag != null) {
            Text(
                tag.uppercase(),
                style = MaterialTheme.typography.labelSmall,
                letterSpacing = 0.09.em,
                color = tone,
                modifier = Modifier.padding(bottom = 7.dp),
            )
        }

        Text(
            title,
            style = MaterialTheme.typography.headlineSmall,
            modifier = Modifier.padding(bottom = 14.dp),
        )

        content()
        Spacer(Modifier.height(24.dp))
    }
}

/** Карточка «Статус»: плашка текущего состояния и кнопка, которая это состояние меняет. */
@Composable
internal fun PermActionRow(
    status: PermissionStatus,
    actionLabel: String,
    onRequest: () -> Unit,
    onOpenSettings: () -> Unit = {},
) {
    val colors = MaterialTheme.colorScheme
    val success = MaterialTheme.extendedColors.success
    val granted = status == PermissionStatus.Granted
    OutlinedCard(
        border = BorderStroke(1.dp, if (granted) success.copy(alpha = 0.27f) else colors.outlineVariant),
    ) {
        Row(
            modifier = Modifier.fillMaxWidth().padding(horizontal = 15.dp, vertical = 13.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(stringResource(R.string.permissions_status), style = MaterialTheme.typography.labelSmall, color = colors.onSurfaceVariant)
            StatusBadge(status)
        }
        HorizontalDivider()
        Box(modifier = Modifier.fillMaxWidth().padding(horizontal = 15.dp, vertical = 12.dp)) {
            when (status) {
                PermissionStatus.Granted -> Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.Center,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Icon(Icons.Rounded.Check, contentDescription = null, tint = success, modifier = Modifier.size(17.dp))
                    Spacer(Modifier.width(6.dp))
                    Text(stringResource(R.string.permissions_status_granted), style = MaterialTheme.typography.labelLarge, color = success)
                }
                PermissionStatus.Blocked -> Column {
                    ToneOutlinedButton(
                        onClick = onOpenSettings,
                        tone = colors.primary,
                        compact = true,
                        modifier = Modifier.fillMaxWidth(),
                    ) { Text(stringResource(R.string.permissions_open_settings)) }
                    Text(
                        stringResource(R.string.permissions_status_blocked),
                        style = MaterialTheme.typography.bodySmall,
                        color = colors.muted,
                        textAlign = TextAlign.Center,
                        modifier = Modifier.fillMaxWidth().padding(top = 8.dp),
                    )
                }
                PermissionStatus.Denied -> ToneOutlinedButton(
                    onClick = onRequest,
                    tone = colors.primary,
                    compact = true,
                    modifier = Modifier.fillMaxWidth(),
                ) { Text(stringResource(R.string.permissions_retry)) }
                PermissionStatus.Idle -> CtaButton(
                    onClick = onRequest,
                    compact = true,
                    modifier = Modifier.fillMaxWidth(),
                ) { Text(actionLabel) }
            }
        }
    }
}

@Composable
internal fun StatusBadge(status: PermissionStatus) {
    val (label, tone) = when (status) {
        PermissionStatus.Idle -> stringResource(R.string.permissions_status_idle) to MaterialTheme.colorScheme.onSurfaceVariant
        PermissionStatus.Granted -> stringResource(R.string.permissions_status_granted) to MaterialTheme.extendedColors.success
        PermissionStatus.Denied, PermissionStatus.Blocked -> stringResource(R.string.permissions_status_denied) to MaterialTheme.colorScheme.error
    }
    StatusPill(label = label, tone = tone, uppercase = false)
}

@Composable
internal fun Consequence(text: String) {
    val prefix = stringResource(R.string.permissions_consequence_prefix)
    val colors = MaterialTheme.colorScheme
    OutlinedCard {
        Row(modifier = Modifier.padding(12.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            Icon(
                Icons.Outlined.WarningAmber,
                contentDescription = null,
                tint = MaterialTheme.extendedColors.warning,
                modifier = Modifier.size(16.dp),
            )
            Text(
                buildAnnotatedString {
                    withStyle(SpanStyle(color = colors.onSurface, fontWeight = FontWeight.W700)) {
                        append(prefix)
                    }
                    append(text)
                },
                style = MaterialTheme.typography.bodySmall,
                color = colors.onSurfaceVariant,
            )
        }
    }
}

internal fun Context.findActivity(): Activity =
    generateSequence(this) { (it as? ContextWrapper)?.baseContext }
        .filterIsInstance<Activity>()
        .first()

internal fun Context.appSettingsIntent(): Intent =
    Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS).apply {
        data = Uri.fromParts("package", packageName, null)
    }
