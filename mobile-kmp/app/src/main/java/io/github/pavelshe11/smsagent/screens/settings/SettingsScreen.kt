package io.github.pavelshe11.smsagent.screens.settings

import androidx.annotation.StringRes
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.outlined.Dns
import androidx.compose.material.icons.outlined.LinkOff
import androidx.compose.material.icons.outlined.StarBorder
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.ListItem
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.OutlinedTextFieldDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.arkivanov.decompose.extensions.compose.subscribeAsState
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.store.GatewayState
import io.github.pavelshe11.smsagent.ui.compose.AgentScreen
import io.github.pavelshe11.smsagent.ui.compose.CtaButton
import io.github.pavelshe11.smsagent.ui.compose.GhostButton
import io.github.pavelshe11.smsagent.ui.compose.IconTile
import io.github.pavelshe11.smsagent.ui.compose.ToneOutlinedButton
import io.github.pavelshe11.smsagent.ui.compose.rememberOnResumeState
import io.github.pavelshe11.smsagent.ui.theme.SmsAgentTheme
import io.github.pavelshe11.smsagent.ui.theme.extendedColors
import io.github.pavelshe11.smsagent.ui.theme.muted

@Composable
fun SettingsScreen(component: SettingsComponent) {
    val state by component.state.collectAsState()
    val confirmSlot by component.confirmSheet.subscribeAsState()
    val isDefaultSmsApp = component.rememberOnResumeState { ctx ->
        ctx.appGraph.smsPermissionChecker.isDefaultSmsApp()
    }

    SettingsScreenContent(
        state = state,
        urlDraft = state.urlDraft,
        urlError = state.urlError,
        onUnbind = component::showConfirmSheet,
        onUrlDraftChange = component::onUrlDraftChange,
        onSaveUrl = component::onSaveUrl,
        isDefaultSmsApp = isDefaultSmsApp,
        onSetAsDefaultSmsApp = component::showSettingsDefaultApp,
    )

    confirmSlot.child?.instance?.also { confirmComponent ->
        UnbindConfirmSheet(
            onCancel = confirmComponent.onDismiss,
            onConfirm = confirmComponent.onConfirm,
        )
    }
}

@Composable
internal fun SettingsScreenContent(
    state: GatewayState,
    urlDraft: String = "",
    @StringRes urlError: Int? = null,
    onUnbind: () -> Unit,
    onUrlDraftChange: (String) -> Unit,
    onSaveUrl: () -> Unit,
    isDefaultSmsApp: Boolean = false,
    onSetAsDefaultSmsApp: () -> Unit = {},
) {
    AgentScreen(
        eyebrow = stringResource(R.string.agent_eyebrow),
        title = stringResource(R.string.settings_title),
        spacing = 20.dp,
    ) {
        ServerSection(
            serverUrl = state.serverUrl ?: "",
            urlDraft = urlDraft,
            urlError = urlError,
            onUrlDraftChange = onUrlDraftChange,
            onSaveUrl = onSaveUrl,
        )
        DeviceSection(
            deviceName = state.deviceName,
            agentId = state.agentId,
            appVersion = state.appVersion,
            isDefaultSmsApp = isDefaultSmsApp,
        )
        AnimatedVisibility(
            visible = !isDefaultSmsApp,
            enter = expandVertically(animationSpec = tween(300)) + fadeIn(animationSpec = tween(300)),
            exit = shrinkVertically(animationSpec = tween(300)) + fadeOut(animationSpec = tween(200)),
        ) {
            DefaultSmsSection(onSetAsDefault = onSetAsDefaultSmsApp)
        }
        UnbindSection(onConfirm = onUnbind)
    }
}

@Composable
private fun ServerSection(
    serverUrl: String,
    urlDraft: String,
    @StringRes urlError: Int?,
    onUrlDraftChange: (String) -> Unit,
    onSaveUrl: () -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    val saved = urlDraft.trim() == serverUrl
    Column {
        SectionLabel(stringResource(R.string.settings_server_section))
        OutlinedCard {
            OutlinedTextField(
                value = urlDraft,
                onValueChange = onUrlDraftChange,
                modifier = Modifier.fillMaxWidth().padding(start = 16.dp, end = 16.dp, top = 14.dp, bottom = 12.dp),
                label = { Text(stringResource(R.string.settings_server_address)) },
                leadingIcon = { Icon(Icons.Outlined.Dns, contentDescription = null) },
                textStyle = MaterialTheme.typography.bodyMedium.copy(
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.W600,
                ),
                singleLine = true,
                isError = urlError != null,
                supportingText = urlError?.let { { Text(stringResource(it)) } },
                shape = MaterialTheme.shapes.small,
                colors = OutlinedTextFieldDefaults.colors(
                    focusedContainerColor = colors.background,
                    unfocusedContainerColor = colors.background,
                    errorContainerColor = colors.background,
                    unfocusedBorderColor = colors.outlineVariant,
                ),
            )
            HorizontalDivider()
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 12.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically,
            ) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    if (saved) {
                        Icon(
                            Icons.Rounded.Check,
                            contentDescription = null,
                            tint = MaterialTheme.extendedColors.success,
                            modifier = Modifier.size(14.dp),
                        )
                    }
                    Text(
                        text = stringResource(if (saved) R.string.settings_server_saved else R.string.settings_server_unsaved),
                        style = MaterialTheme.typography.labelMedium,
                        color = if (saved) MaterialTheme.extendedColors.success else colors.onSurfaceVariant,
                    )
                }
                if (saved) {
                    GhostButton(onClick = onSaveUrl, enabled = false, compact = true) { Text(stringResource(R.string.settings_server_save)) }
                } else {
                    CtaButton(onClick = onSaveUrl, compact = true) { Text(stringResource(R.string.settings_server_save)) }
                }
            }
        }
        Hint(stringResource(R.string.settings_server_hint))
    }
}

@Composable
private fun DeviceSection(deviceName: String, agentId: String, appVersion: String, isDefaultSmsApp: Boolean) {
    val colors = MaterialTheme.colorScheme
    Column {
        SectionLabel(stringResource(R.string.settings_device_section))
        OutlinedCard {
            InfoRow(label = stringResource(R.string.settings_device_name), value = deviceName)
            HorizontalDivider()
            InfoRow(label = stringResource(R.string.settings_agent_id), value = agentId, mono = true)
            HorizontalDivider()
            InfoRow(
                label = stringResource(R.string.settings_sms_access),
                value = if (isDefaultSmsApp) stringResource(R.string.permissions_default_tab) else stringResource(R.string.settings_sms_access_direct),
                dot = if (isDefaultSmsApp) colors.primary else MaterialTheme.extendedColors.success,
            )
            HorizontalDivider()
            InfoRow(label = stringResource(R.string.settings_app_version), value = appVersion)
        }
        if (isDefaultSmsApp) {
            Hint(stringResource(R.string.settings_sms_role_hint))
        }
    }
}

@Composable
private fun DefaultSmsSection(onSetAsDefault: () -> Unit) {
    val colors = MaterialTheme.colorScheme
    Column {
        SectionLabel(stringResource(R.string.settings_upgrade_section))
        OutlinedCard {
            ListItem(
                leadingContent = { IconTile(Icons.Outlined.StarBorder, tint = colors.primary) },
                headlineContent = {
                    Text(stringResource(R.string.settings_not_default), style = MaterialTheme.typography.titleSmall)
                },
                supportingContent = { Text(stringResource(R.string.settings_default_benefits)) },
            )
            HorizontalDivider()
            ToneOutlinedButton(
                onClick = onSetAsDefault,
                tone = colors.primary,
                compact = true,
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 14.dp),
            ) {
                Icon(Icons.Outlined.StarBorder, contentDescription = null, modifier = Modifier.size(16.dp))
                Spacer(Modifier.width(8.dp))
                Text(stringResource(R.string.settings_set_default), textAlign = TextAlign.Center)
            }
        }
        Hint(stringResource(R.string.settings_default_hint))
    }
}

@Composable
private fun UnbindSection(onConfirm: () -> Unit) {
    Column(horizontalAlignment = Alignment.CenterHorizontally) {
        ToneOutlinedButton(
            onClick = onConfirm,
            tone = MaterialTheme.colorScheme.error,
            modifier = Modifier.fillMaxWidth(),
        ) {
            Icon(Icons.Outlined.LinkOff, contentDescription = null, modifier = Modifier.size(18.dp))
            Spacer(Modifier.width(8.dp))
            Text(stringResource(R.string.settings_unbind_device))
        }
        Text(
            stringResource(R.string.settings_unbind_hint),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.muted,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(top = 8.dp),
        )
    }
}

@Composable
private fun SectionLabel(text: String) {
    Text(
        text.uppercase(),
        style = MaterialTheme.typography.labelSmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.padding(start = 4.dp, bottom = 10.dp),
    )
}

@Composable
private fun Hint(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.muted,
        modifier = Modifier.padding(top = 6.dp, start = 4.dp),
    )
}

@Composable
private fun InfoRow(label: String, value: String, mono: Boolean = false, dot: Color? = null) {
    ListItem(
        headlineContent = {
            Text(
                label,
                style = MaterialTheme.typography.bodyMedium,
                fontWeight = FontWeight.W600,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        },
        trailingContent = {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                if (dot != null) Box(Modifier.size(6.dp).background(dot, CircleShape))
                Text(
                    value,
                    style = MaterialTheme.typography.bodyLarge,
                    fontWeight = FontWeight.W700,
                    fontFamily = if (mono) FontFamily.Monospace else null,
                    color = MaterialTheme.colorScheme.onSurface,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.widthIn(max = 200.dp),
                )
            }
        },
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun UnbindConfirmSheet(onCancel: () -> Unit, onConfirm: () -> Unit) {
    val colors = MaterialTheme.colorScheme
    ModalBottomSheet(onDismissRequest = onCancel) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(start = 24.dp, end = 24.dp, bottom = 24.dp)
                .navigationBarsPadding(),
        ) {
            Surface(
                modifier = Modifier.size(56.dp),
                shape = CircleShape,
                color = colors.error.copy(alpha = 0.12f),
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Icon(
                        Icons.Outlined.LinkOff,
                        contentDescription = null,
                        tint = colors.error,
                        modifier = Modifier.size(26.dp),
                    )
                }
            }
            Text(
                stringResource(R.string.settings_unbind_confirm_title),
                style = MaterialTheme.typography.titleLarge,
                modifier = Modifier.padding(top = 14.dp),
            )
            Text(
                stringResource(R.string.settings_unbind_confirm_message),
                style = MaterialTheme.typography.bodyMedium,
                color = colors.onSurfaceVariant,
                modifier = Modifier.padding(top = 8.dp),
            )
            Row(
                modifier = Modifier.padding(top = 20.dp),
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                GhostButton(onClick = onCancel, modifier = Modifier.weight(1f)) { Text(stringResource(R.string.action_cancel)) }
                ToneOutlinedButton(onClick = onConfirm, tone = colors.error, modifier = Modifier.weight(1f)) {
                    Text(stringResource(R.string.settings_unbind_confirm))
                }
            }
        }
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "Settings Tab")
@Composable
private fun PreviewSettings() {
    SmsAgentTheme {
        SettingsScreenContent(
            state = GatewayState(),
            urlDraft = "",
            onUnbind = {},
            onUrlDraftChange = {},
            onSaveUrl = {},
            isDefaultSmsApp = false,
            onSetAsDefaultSmsApp = {},
        )
    }
}

@Preview(showBackground = true, showSystemUi = true, name = "Settings — Confirm Sheet")
@Composable
private fun PreviewUnbindSheet() {
    SmsAgentTheme {
        Box(modifier = Modifier.background(MaterialTheme.colorScheme.background)) {
            UnbindConfirmSheet(onCancel = {}, onConfirm = {})
        }
    }
}
