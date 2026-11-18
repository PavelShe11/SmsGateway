package io.github.pavelshe11.smsagent.screens.permissions

import android.app.role.RoleManager
import android.content.Intent
import android.os.Build
import android.provider.Telephony
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.outlined.StarBorder
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.ui.compose.ToneCallout
import io.github.pavelshe11.smsagent.ui.compose.rememberOnResumeState
import io.github.pavelshe11.smsagent.ui.theme.extendedColors

@Composable
internal fun DefaultScreen(component: DefaultComponent) {
    val context = LocalContext.current

    val isDefault = component.rememberOnResumeState { ctx ->
        ctx.appGraph.smsPermissionChecker.isDefaultSmsApp()
    }

    val status = if (isDefault) PermissionStatus.Granted else PermissionStatus.Idle

    val launcher = rememberLauncherForActivityResult(
        ActivityResultContracts.StartActivityForResult()
    ) {}

    PermPage(
        icon = Icons.Outlined.StarBorder,
        tag = stringResource(R.string.permissions_default_tag),
        title = stringResource(R.string.permissions_default_title),
    ) {
        Text(
            stringResource(R.string.permissions_default_description),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Spacer(Modifier.height(18.dp))
        PermActionRow(
            status = status,
            actionLabel = stringResource(R.string.permissions_default_action),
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
            val success = MaterialTheme.extendedColors.success
            ToneCallout(tone = success) {
                Icon(Icons.Rounded.Check, contentDescription = null, tint = success, modifier = Modifier.size(15.dp))
                Text(
                    stringResource(R.string.permissions_default_sms_access),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}
