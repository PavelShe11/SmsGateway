package io.github.pavelshe11.smsagent.screens.permissions

import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.BatteryChargingFull
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.ui.compose.rememberOnResumeState

@Composable
internal fun BackgroundScreen(component: PermissionComponent) {
    val context = LocalContext.current
    val allowed = component.rememberOnResumeState {
        it.appGraph.smsPermissionChecker.isBackgroundOperationAllowed()
    }
    var settingsUnavailable by remember { mutableStateOf(false) }
    BackgroundScreenContent(
        allowed = allowed,
        settingsUnavailable = settingsUnavailable,
        onRequest = { settingsUnavailable = !openBackgroundSettings(context.findActivity()) },
        onAppDetails = { settingsUnavailable = !openAppDetails(context.findActivity()) },
    )
}

@Composable
internal fun BackgroundScreenContent(
    allowed: Boolean,
    settingsUnavailable: Boolean,
    onRequest: () -> Unit,
    onAppDetails: () -> Unit,
) {
    PermPage(
        icon = Icons.Outlined.BatteryChargingFull,
        tag = stringResource(R.string.permissions_background_tag),
        title = stringResource(R.string.permissions_background_title),
    ) {
        Text(
            stringResource(R.string.permissions_background_description),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Spacer(Modifier.height(18.dp))
        PermActionRow(
            status = if (allowed) PermissionStatus.Granted else PermissionStatus.Idle,
            actionLabel = stringResource(R.string.permissions_background_action),
            onRequest = onRequest,
        )
        Spacer(Modifier.height(14.dp))
        if (!allowed) {
            Consequence(stringResource(R.string.permissions_background_consequence))
            Spacer(Modifier.height(14.dp))
        }
        Text(
            stringResource(R.string.permissions_background_instructions),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Spacer(Modifier.height(14.dp))
        Text(
            stringResource(R.string.permissions_background_vendor_settings),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        TextButton(onClick = onAppDetails) { Text(stringResource(R.string.permissions_app_details)) }
        if (settingsUnavailable) {
            Text(
                stringResource(R.string.permissions_background_settings_error),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
            )
        }
    }
}
