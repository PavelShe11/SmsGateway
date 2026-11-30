package io.github.pavelshe11.smsagent.screens.permissions

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedCard
import androidx.compose.material3.Surface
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

@Composable
internal fun RiskScreen(component: RiskComponent) {
    val colors = MaterialTheme.colorScheme
    val state by component.state.collectAsState()

    PermPage(
        icon = Icons.Outlined.Shield,
        tag = stringResource(R.string.permissions_risk_tag),
        title = stringResource(R.string.permissions_risk_title),
    ) {
        Text(
            stringResource(R.string.permissions_risk_description),
            style = MaterialTheme.typography.bodyMedium,
            color = colors.onSurfaceVariant,
        )

        Spacer(Modifier.height(16.dp))

        OutlinedCard {
            Column(modifier = Modifier.padding(13.dp), verticalArrangement = Arrangement.spacedBy(9.dp)) {
                listOf(
                    stringResource(R.string.permissions_risk_account_warning),
                    stringResource(R.string.permissions_risk_activity_warning),
                    stringResource(R.string.permissions_risk_disconnect_warning),
                ).forEach { text ->
                    Row(horizontalArrangement = Arrangement.spacedBy(9.dp)) {
                        Box(Modifier.padding(top = 7.dp).size(4.dp).background(colors.primary, CircleShape))
                        Text(text, style = MaterialTheme.typography.bodySmall, color = colors.onSurfaceVariant)
                    }
                }
            }
        }

        Spacer(Modifier.height(18.dp))

        Surface(
            onClick = component::acceptRisk,
            modifier = Modifier.fillMaxWidth(),
            shape = MaterialTheme.shapes.medium,
            color = if (state.riskAccepted) colors.primary.copy(alpha = 0.07f) else colors.surface,
            border = BorderStroke(1.dp, if (state.riskAccepted) colors.primary else colors.outlineVariant),
        ) {
            Row(
                modifier = Modifier.padding(14.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                // onCheckedChange = null: нажатие обрабатывает вся карточка, а не сам чекбокс.
                Checkbox(checked = state.riskAccepted, onCheckedChange = null)
                Text(
                    stringResource(R.string.permissions_risk_acceptance),
                    style = MaterialTheme.typography.bodyMedium,
                    fontWeight = FontWeight.W700,
                    modifier = Modifier.weight(1f),
                )
            }
        }
    }
}
