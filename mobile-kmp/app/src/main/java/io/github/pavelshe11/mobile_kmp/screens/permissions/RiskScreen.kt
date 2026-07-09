package io.github.pavelshe11.mobile_kmp.screens.permissions

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pavelshe11.mobile_kmp.screens.settings.CheckIcon
import io.github.pavelshe11.mobile_kmp.ui.theme.*

@Composable
internal fun RiskScreen(component: RiskComponent) {
    val state by component.state.collectAsState()

    PermPage(
        icon = { Text("🛡", fontSize = 22.sp) },
        tag = "Прежде чем продолжить",
        title = "Риск и доверие",
    ) {
        Text(
            "Приложение получает доступ к чтению и отправке SMS. Уровень риска равен уровню доверия к тому, кто управляет этим аккаунтом.",
            fontSize = 13.5.sp,
            fontWeight = FontWeight.W500,
            color = TextSecondary,
            lineHeight = 21.sp,
        )

        Spacer(Modifier.height(16.dp))

        Column(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(10.dp))
                .background(Surface)
                .border(1.dp, Border, RoundedCornerShape(10.dp))
                .padding(13.dp),
            verticalArrangement = Arrangement.spacedBy(9.dp),
        ) {
            listOf(
                "Не привязывайте устройство к чужому или непроверенному аккаунту",
                "Проверяйте журнал активности в личном кабинете",
                "При подозрении — сразу отключайте устройство",
            ).forEach { text ->
                Row(horizontalArrangement = Arrangement.spacedBy(9.dp)) {
                    Box(
                        modifier = Modifier
                            .size(4.dp)
                            .clip(CircleShape)
                            .background(Accent)
                            .padding(top = 7.dp)
                    )
                    Text(text, fontSize = 12.5.sp, fontWeight = FontWeight.W500, color = TextSecondary, lineHeight = 18.sp)
                }
            }
        }

        Spacer(Modifier.height(18.dp))

        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(12.dp))
                .background(if (state.riskAccepted) Accent.copy(alpha = 0.07f) else Surface)
                .border(1.dp, if (state.riskAccepted) Accent else Border, RoundedCornerShape(12.dp))
                .clickable(onClick = component::acceptRisk)
                .padding(14.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Box(
                modifier = Modifier
                    .size(24.dp)
                    .clip(RoundedCornerShape(7.dp))
                    .background(if (state.riskAccepted) Accent else Background)
                    .border(2.dp, if (state.riskAccepted) Accent else TextMuted, RoundedCornerShape(7.dp)),
                contentAlignment = Alignment.Center,
            ) {
                if (state.riskAccepted) CheckIcon(size = 14.dp, color = Background)
            }
            Text(
                "Я понимаю риски и осознанно привязываю устройство",
                fontSize = 13.5.sp,
                fontWeight = FontWeight.W700,
                color = TextPrimary,
                lineHeight = 18.sp,
                modifier = Modifier.weight(1f),
            )
        }
    }
}
