package io.github.pavelshe11.smsagent.screens.permissions

import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.core.app.ActivityCompat
import androidx.core.content.ContextCompat
import io.github.pavelshe11.smsagent.ui.compose.rememberOnResumeState

@Composable
internal fun PermissionScreen(
    component: PermissionComponent,
    permissions: Array<String>,
    icon: ImageVector,
    tag: String?,
    title: String,
    description: String,
    actionLabel: String,
    consequence: String? = null,
    headerExtra: (@Composable ColumnScope.() -> Unit)? = null,
) {
    val context = LocalContext.current

    val isGranted = component.rememberOnResumeState { ctx ->
        permissions.all { p ->
            ContextCompat.checkSelfPermission(ctx, p) == PackageManager.PERMISSION_GRANTED
        }
    }

    var wasRequested by rememberSaveable { mutableStateOf(false) }

    val shouldShowRationale = !isGranted &&
        ActivityCompat.shouldShowRequestPermissionRationale(context.findActivity(), permissions[0])

    val status = when {
        isGranted -> PermissionStatus.Granted
        !wasRequested -> PermissionStatus.Idle
        shouldShowRationale -> PermissionStatus.Denied
        else -> PermissionStatus.Blocked
    }

    val launcher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestMultiplePermissions()
    ) { wasRequested = true }

    val settingsLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.StartActivityForResult()
    ) {}

    PermPage(icon = icon, tag = tag, title = title) {
        Text(description, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)

        if (headerExtra != null) {
            Spacer(Modifier.height(14.dp))
            headerExtra()
        }

        Spacer(Modifier.height(18.dp))

        PermActionRow(
            status = status,
            actionLabel = actionLabel,
            onRequest = { launcher.launch(permissions) },
            onOpenSettings = { settingsLauncher.launch(context.appSettingsIntent()) },
        )

        if (consequence != null) {
            Spacer(Modifier.height(16.dp))
            Consequence(consequence)
        }
    }
}
