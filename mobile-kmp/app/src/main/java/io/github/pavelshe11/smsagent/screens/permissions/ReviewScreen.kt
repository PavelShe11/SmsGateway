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
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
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

    data class ReviewRow(
        val label: String,
        val status: PermissionStatus,
        val required: Boolean,
        val note: String?,
        val onJump: () -> Unit,
    )

    val rows = buildList {
        add(ReviewRow("Риск принят", if (state.riskAccepted) PermissionStatus.Granted else PermissionStatus.Idle, true, null, actions.risk))
        add(ReviewRow("SMS", if (smsGranted) PermissionStatus.Granted else PermissionStatus.Idle, true, if (isDefault) "через роль" else null, actions.sms))
        add(ReviewRow("Телефон", if (phoneGranted) PermissionStatus.Granted else PermissionStatus.Idle, false, null, actions.phone))
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            add(ReviewRow("Уведомления", if (notifGranted) PermissionStatus.Granted else PermissionStatus.Idle, false, null, actions.notifications ?: {}))
        }
        add(ReviewRow("Приложение по умолчанию", if (isDefault) PermissionStatus.Granted else PermissionStatus.Idle, false, null, actions.default))
    }

    PermPage(
        icon = Icons.Rounded.Check,
        tag = "Финальная проверка",
        title = "Фактические статусы",
        tone = MaterialTheme.extendedColors.success,
    ) {
        Text(
            "Проверьте реальные статусы. Если чего-то не хватает — вернитесь и запросите ещё раз.",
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
                                Text("· нужно", style = MaterialTheme.typography.labelSmall, fontWeight = FontWeight.W800, color = colors.primary)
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
                    if (!state.riskAccepted) "Примите риск на первой странице, чтобы завершить."
                    else "Кнопка «Готово» станет активной, когда SMS будет «Разрешено».",
                    style = MaterialTheme.typography.bodySmall,
                    fontWeight = FontWeight.W600,
                    color = warning,
                )
            }
        }
    }
}
