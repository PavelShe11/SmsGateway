package io.github.pavelshe11.mobile_kmp.screens.permissions

import android.app.role.RoleManager
import android.content.Intent
import android.os.Build
import android.provider.Telephony
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pavelshe11.mobile_kmp.screens.settings.CheckIcon
import io.github.pavelshe11.mobile_kmp.ui.compose.rememberOnResumeState
import io.github.pavelshe11.mobile_kmp.ui.theme.*

@Composable
internal fun DefaultScreen(component: DefaultComponent) {
    val context = LocalContext.current

    val isDefault = component.rememberOnResumeState { ctx ->
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            ctx.getSystemService(RoleManager::class.java).isRoleHeld(RoleManager.ROLE_SMS)
        } else {
            Telephony.Sms.getDefaultSmsPackage(ctx) == ctx.packageName
        }
    }

    val status = if (isDefault) PermissionStatus.Granted else PermissionStatus.Idle

    val launcher = rememberLauncherForActivityResult(
        ActivityResultContracts.StartActivityForResult()
    ) {}

    PermPage(
        icon = { Text("★", fontSize = 22.sp) },
        tag = "Опционально · апгрейд",
        title = "SMS-приложение\nпо умолчанию",
    ) {
        Text(
            "Это не условие работы, а расширение возможностей: снимаются ограничения на фоновую работу и повышается стабильность доставки.",
            fontSize = 13.5.sp,
            fontWeight = FontWeight.W500,
            color = TextSecondary,
            lineHeight = 21.sp,
        )
        Spacer(Modifier.height(18.dp))
        PermActionRow(
            status = status,
            actionLabel = "Сделать по умолчанию",
            onRequest = {
                val intent = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
                    context.getSystemService(RoleManager::class.java)
                        .createRequestRoleIntent(RoleManager.ROLE_SMS)
                } else {
                    Intent(Telephony.Sms.Intents.ACTION_CHANGE_DEFAULT)
                        .putExtra(Telephony.Sms.Intents.EXTRA_PACKAGE_NAME, context.packageName)
                }
                launcher.launch(intent)
            },
        )

        if (isDefault) {
            Spacer(Modifier.height(14.dp))
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .clip(RoundedCornerShape(10.dp))
                    .background(Success.copy(alpha = 0.06f))
                    .border(1.dp, Success.copy(alpha = 0.21f), RoundedCornerShape(10.dp))
                    .padding(12.dp),
                horizontalArrangement = Arrangement.spacedBy(9.dp),
            ) {
                CheckIcon(size = 15.dp, color = Success)
                Text(
                    "SMS-доступ удерживается ролью — шаг «Доступ к SMS» больше не нужен как отдельное разрешение.",
                    fontSize = 12.5.sp,
                    fontWeight = FontWeight.W500,
                    color = TextSecondary,
                    lineHeight = 18.sp,
                )
            }
        }
    }
}
