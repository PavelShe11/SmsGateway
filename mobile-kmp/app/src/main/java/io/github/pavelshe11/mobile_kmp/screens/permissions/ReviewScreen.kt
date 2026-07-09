package io.github.pavelshe11.mobile_kmp.screens.permissions

import android.Manifest
import android.app.role.RoleManager
import android.content.pm.PackageManager
import android.os.Build
import android.provider.Telephony
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.core.content.ContextCompat
import io.github.pavelshe11.mobile_kmp.screens.home.ChevronRightIcon
import io.github.pavelshe11.mobile_kmp.screens.settings.CheckIcon
import io.github.pavelshe11.mobile_kmp.ui.compose.rememberOnResumeState
import io.github.pavelshe11.mobile_kmp.ui.theme.*

@Composable
internal fun ReviewScreen(component: ReviewComponent, canFinish: Boolean) {
    val state by component.state.collectAsState()
    val actions = component.jumpActions

    val smsGranted = component.rememberOnResumeState { ctx ->
        ContextCompat.checkSelfPermission(ctx, Manifest.permission.SEND_SMS) == PackageManager.PERMISSION_GRANTED
    }
    val phoneGranted = component.rememberOnResumeState { ctx ->
        ContextCompat.checkSelfPermission(ctx, Manifest.permission.READ_PHONE_STATE) == PackageManager.PERMISSION_GRANTED
    }
    val notifGranted = component.rememberOnResumeState { ctx ->
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU)
            ContextCompat.checkSelfPermission(ctx, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
        else true
    }
    val isDefault = component.rememberOnResumeState { ctx ->
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q)
            ctx.getSystemService(RoleManager::class.java).isRoleHeld(RoleManager.ROLE_SMS)
        else
            Telephony.Sms.getDefaultSmsPackage(ctx) == ctx.packageName
    }

    data class Row(
        val label: String,
        val status: PermissionStatus,
        val required: Boolean,
        val note: String?,
        val onJump: () -> Unit,
    )

    val rows = buildList {
        add(Row("Риск принят", if (state.riskAccepted) PermissionStatus.Granted else PermissionStatus.Idle, true, null, actions.risk))
        add(Row("SMS", if (smsGranted) PermissionStatus.Granted else PermissionStatus.Idle, true, if (isDefault) "через роль" else null, actions.sms))
        add(Row("Телефон", if (phoneGranted) PermissionStatus.Granted else PermissionStatus.Idle, false, null, actions.phone))
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            add(Row("Уведомления", if (notifGranted) PermissionStatus.Granted else PermissionStatus.Idle, false, null, actions.notifications ?: {}))
        }
        add(Row("Приложение по умолчанию", if (isDefault) PermissionStatus.Granted else PermissionStatus.Idle, false, null, actions.default))
    }

    PermPage(
        icon = { CheckIcon(size = 24.dp, color = Success) },
        tag = "Финальная проверка",
        title = "Фактические статусы",
    ) {
        Text(
            "Проверьте реальные статусы. Если чего-то не хватает — вернитесь и запросите ещё раз.",
            fontSize = 13.5.sp,
            fontWeight = FontWeight.W500,
            color = TextSecondary,
            lineHeight = 21.sp,
        )
        Spacer(Modifier.height(14.dp))

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(Surface)
                .border(1.dp, Border, RoundedCornerShape(12.dp)),
        ) {
            rows.forEachIndexed { idx, row ->
                androidx.compose.foundation.layout.Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable(onClick = row.onJump)
                        .padding(horizontal = 15.dp, vertical = 13.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Column(modifier = Modifier.weight(1f)) {
                        androidx.compose.foundation.layout.Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            Text(
                                row.label,
                                fontSize = 14.sp,
                                fontWeight = FontWeight.W700,
                                color = if (row.status == PermissionStatus.Granted) TextPrimary else TextSecondary,
                            )
                            if (row.note != null) Text(row.note, fontSize = 11.sp, fontWeight = FontWeight.W600, color = TextMuted)
                            if (row.required && row.status != PermissionStatus.Granted) {
                                Text("· нужно", fontSize = 11.sp, fontWeight = FontWeight.W800, color = Accent)
                            }
                        }
                    }
                    Spacer(Modifier.width(8.dp))
                    StatusBadge(row.status)
                    Spacer(Modifier.width(6.dp))
                    ChevronRightIcon(size = 15.dp, color = TextMuted)
                }
                if (idx < rows.lastIndex) HorizontalDivider(color = Border, thickness = 1.dp)
            }
        }

        if (!canFinish) {
            Spacer(Modifier.height(14.dp))
            androidx.compose.foundation.layout.Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Text("⚠", fontSize = 13.sp, color = Color(0xFFF59E0B))
                Text(
                    if (!state.riskAccepted) "Примите риск на первой странице, чтобы завершить."
                    else "Кнопка «Готово» станет активной, когда SMS будет «Разрешено».",
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.W600,
                    color = Color(0xFFF59E0B),
                    lineHeight = 18.sp,
                )
            }
        }
    }
}
