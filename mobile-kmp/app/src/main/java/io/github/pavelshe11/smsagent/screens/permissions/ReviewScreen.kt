package io.github.pavelshe11.smsagent.screens.permissions

import android.os.Build
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.ui.compose.rememberOnResumeState
import io.github.pavelshe11.smsagent.ui.theme.extendedColors
import io.github.pavelshe11.smsagent.ui.theme.muted

@Composable
internal fun ReviewScreen(component: ReviewComponent, canFinish: Boolean) {
    val colors = MaterialTheme.colorScheme
    val state by component.state.collectAsState()
    val actions = component.jumpActions

    val smsGranted = component.rememberOnResumeState { ctx -> ctx.appGraph.smsPermissionChecker.isSmsGranted() }
    val phoneGranted = component.rememberOnResumeState { ctx -> ctx.appGraph.smsPermissionChecker.isPhoneGranted() }
    val notifGranted = component.rememberOnResumeState { ctx -> ctx.appGraph.smsPermissionChecker.isNotificationsGranted() }
    val isDefault = component.rememberOnResumeState { ctx ->
        ctx.appGraph.smsPermissionChecker.isDefaultSmsApp()
    }

    val backgroundAllowed = component.rememberOnResumeState {
        it.appGraph.smsPermissionChecker.isBackgroundOperationAllowed()
    }

    data class ReviewRow(
        val label: String,
        val status: PermissionStatus,
        val required: Boolean,
        val note: String?,
        val onJump: () -> Unit,
    )

    val rows = buildList {
        add(ReviewRow(stringResource(R.string.permissions_review_risk), if (state.riskAccepted) PermissionStatus.Granted else PermissionStatus.Idle, true, null, actions.risk))
        add(ReviewRow(stringResource(R.string.permissions_sms_tab), if (smsGranted) PermissionStatus.Granted else PermissionStatus.Idle, true, if (isDefault) stringResource(R.string.permissions_review_via_role) else null, actions.sms))
        add(ReviewRow(stringResource(R.string.permissions_phone_title), if (phoneGranted) PermissionStatus.Granted else PermissionStatus.Idle, false, null, actions.phone))
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            add(ReviewRow(stringResource(R.string.permissions_notifications_title), if (notifGranted) PermissionStatus.Granted else PermissionStatus.Idle, false, null, actions.notifications ?: {}))
        }
        add(ReviewRow(stringResource(R.string.permissions_review_default), if (isDefault) PermissionStatus.Granted else PermissionStatus.Idle, false, null, actions.default))
        add(ReviewRow(
            label = stringResource(R.string.permissions_background_title),
            status = if (backgroundAllowed) PermissionStatus.Granted else PermissionStatus.Idle,
            required = false,
            note = stringResource(R.string.permissions_review_battery),
            onJump = actions.background,
        ))
    }

    PermPage(
        icon = Icons.Rounded.Check,
        tag = stringResource(R.string.permissions_review_tag),
        title = stringResource(R.string.permissions_review_title),
        tone = MaterialTheme.extendedColors.success,
    ) {
        Text(
            stringResource(R.string.permissions_review_description),
            style = MaterialTheme.typography.bodyMedium,
            color = colors.onSurfaceVariant,
        )
        Spacer(Modifier.height(14.dp))

        OutlinedCard {
            rows.forEachIndexed { idx, row ->
                ListItem(
                    modifier = Modifier.clickable(onClick = row.onJump),
                    headlineContent = {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            Text(
                                row.label,
                                style = MaterialTheme.typography.bodyLarge,
                                fontWeight = FontWeight.W700,
                                color = if (row.status == PermissionStatus.Granted) colors.onSurface else colors.onSurfaceVariant,
                            )
                            if (row.note != null) {
                                Text(row.note, style = MaterialTheme.typography.labelSmall, color = colors.muted)
                            }
                            if (row.required && row.status != PermissionStatus.Granted) {
                                Text(stringResource(R.string.permissions_review_required), style = MaterialTheme.typography.labelSmall, fontWeight = FontWeight.W800, color = colors.primary)
                            }
                        }
                    },
                    trailingContent = {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            StatusBadge(row.status)
                            Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = colors.muted, modifier = Modifier.size(18.dp))
                        }
                    },
                )
                if (idx < rows.lastIndex) HorizontalDivider()
            }
        }

        if (!canFinish) {
            val warning = MaterialTheme.extendedColors.warning
            Spacer(Modifier.height(14.dp))
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Icon(Icons.Outlined.WarningAmber, contentDescription = null, tint = warning, modifier = Modifier.size(15.dp))
                Text(
                    if (!state.riskAccepted) stringResource(R.string.permissions_review_accept_risk)
                    else stringResource(R.string.permissions_review_grant_sms),
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.W600,
                    color = warning,
                )
            }
        }
    }
}
