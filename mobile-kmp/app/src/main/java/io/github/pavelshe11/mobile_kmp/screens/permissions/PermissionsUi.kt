package io.github.pavelshe11.mobile_kmp.screens.permissions

import android.app.Activity
import android.content.Context
import android.content.ContextWrapper
import android.content.Intent
import android.net.Uri
import android.provider.Settings
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pavelshe11.mobile_kmp.screens.settings.CheckIcon
import io.github.pavelshe11.mobile_kmp.ui.theme.*

enum class PermissionStatus { Idle, Granted, Denied, Blocked }

@Composable
internal fun PermPage(
    icon: @Composable () -> Unit,
    tag: String?,
    title: String,
    content: @Composable ColumnScope.() -> Unit,
) {
    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(horizontal = 22.dp, vertical = 4.dp),
    ) {
        Box(
            modifier = Modifier
                .size(54.dp)
                .clip(RoundedCornerShape(16.dp))
                .background(Surface)
                .border(1.dp, Border, RoundedCornerShape(16.dp)),
            contentAlignment = Alignment.Center,
        ) { icon() }

        Spacer(Modifier.height(18.dp))

        if (tag != null) {
            Text(
                tag.uppercase(),
                fontSize = 11.sp,
                fontWeight = FontWeight.W800,
                letterSpacing = 0.9.sp,
                color = Accent,
                modifier = Modifier.padding(bottom = 7.dp),
            )
        }

        Text(
            title,
            fontSize = 25.sp,
            fontWeight = FontWeight.W900,
            letterSpacing = (-0.75).sp,
            lineHeight = 27.5.sp,
            color = TextPrimary,
            modifier = Modifier.padding(bottom = 14.dp),
        )

        content()
        Spacer(Modifier.height(24.dp))
    }
}

@Composable
internal fun PermActionRow(
    status: PermissionStatus,
    actionLabel: String,
    onRequest: () -> Unit,
    onOpenSettings: () -> Unit = {},
) {
    val granted = status == PermissionStatus.Granted
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(12.dp))
            .background(Surface)
            .border(
                1.dp,
                if (granted) Success.copy(alpha = 0.27f) else Border,
                RoundedCornerShape(12.dp),
            ),
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .padding(horizontal = 15.dp, vertical = 13.dp),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text("СТАТУС", fontSize = 11.sp, fontWeight = FontWeight.W700, letterSpacing = 0.6.sp, color = TextSecondary)
            StatusBadge(status)
        }
        HorizontalDivider(color = Border, thickness = 1.dp)
        Box(
            modifier = Modifier
                .padding(horizontal = 15.dp, vertical = 12.dp)
                .fillMaxWidth()
        ) {
            when (status) {
                PermissionStatus.Granted -> {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.Center,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        CheckIcon(size = 17.dp, color = Success)
                        Spacer(Modifier.width(6.dp))
                        Text("Разрешено", fontSize = 14.sp, fontWeight = FontWeight.W800, color = Success)
                    }
                }
                PermissionStatus.Blocked -> {
                    Column {
                        OutlinedButton(
                            onClick = onOpenSettings,
                            modifier = Modifier.fillMaxWidth().height(42.dp),
                            shape = RoundedCornerShape(10.dp),
                            border = androidx.compose.foundation.BorderStroke(1.dp, Accent),
                            colors = ButtonDefaults.outlinedButtonColors(contentColor = Accent),
                        ) {
                            Text("Открыть настройки", fontSize = 13.sp, fontWeight = FontWeight.W700)
                        }
                        Spacer(Modifier.height(8.dp))
                        Text(
                            "Android заблокировал повторный запрос — включите разрешение вручную.",
                            fontSize = 11.5.sp,
                            color = TextMuted,
                            textAlign = TextAlign.Center,
                            lineHeight = 16.sp,
                        )
                    }
                }
                PermissionStatus.Denied -> {
                    OutlinedButton(
                        onClick = onRequest,
                        modifier = Modifier.fillMaxWidth().height(42.dp),
                        shape = RoundedCornerShape(10.dp),
                        border = androidx.compose.foundation.BorderStroke(1.dp, Accent),
                        colors = ButtonDefaults.outlinedButtonColors(contentColor = Accent),
                    ) {
                        Text("Запросить снова", fontSize = 13.sp, fontWeight = FontWeight.W700)
                    }
                }
                PermissionStatus.Idle -> {
                    Button(
                        onClick = onRequest,
                        modifier = Modifier.fillMaxWidth().height(42.dp),
                        shape = RoundedCornerShape(10.dp),
                        colors = ButtonDefaults.buttonColors(
                            containerColor = TextPrimary,
                            contentColor = Background,
                        ),
                    ) {
                        Text(actionLabel, fontSize = 13.sp, fontWeight = FontWeight.W700)
                    }
                }
            }
        }
    }
}

@Composable
internal fun StatusBadge(status: PermissionStatus) {
    val (label, color) = when (status) {
        PermissionStatus.Idle -> "Не запрошено" to TextSecondary
        PermissionStatus.Granted -> "Разрешено" to Success
        PermissionStatus.Denied, PermissionStatus.Blocked -> "Отклонено" to Error
    }
    val bg = when (status) {
        PermissionStatus.Granted -> Success.copy(alpha = 0.1f)
        PermissionStatus.Denied, PermissionStatus.Blocked -> Error.copy(alpha = 0.1f)
        else -> SurfaceHi
    }
    Row(
        modifier = Modifier
            .clip(RoundedCornerShape(100.dp))
            .background(bg)
            .padding(horizontal = 10.dp, vertical = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Box(modifier = Modifier.size(6.dp).clip(CircleShape).background(color))
        Text(label, fontSize = 11.sp, fontWeight = FontWeight.W800, letterSpacing = 0.02.sp, color = color)
    }
}

@Composable
internal fun Consequence(text: String) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .background(Surface)
            .border(1.dp, Border, RoundedCornerShape(10.dp))
            .padding(12.dp),
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Text("⚠", fontSize = 14.sp, color = androidx.compose.ui.graphics.Color(0xFFF59E0B))
        Text(
            "Если отказать: $text",
            fontSize = 12.5.sp,
            fontWeight = FontWeight.W500,
            color = TextSecondary,
            lineHeight = 18.sp,
        )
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