package io.github.pavelshe11.mobile_kmp.screens.permissions

import android.Manifest
import android.os.Build
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.arkivanov.decompose.extensions.compose.subscribeAsState
import io.github.pavelshe11.mobile_kmp.appGraph
import io.github.pavelshe11.mobile_kmp.screens.home.ChevronRightIcon
import io.github.pavelshe11.mobile_kmp.ui.compose.rememberOnResumeState
import io.github.pavelshe11.mobile_kmp.ui.theme.*

@Composable
fun PermissionsScreen(component: PermissionsComponent) {
    val pagesState by component.pages.subscribeAsState()
    val riskAccepted by component.riskAccepted.collectAsState()

    val selectedIndex = pagesState.selectedIndex
    val configs = remember(pagesState.items) { pagesState.items.map { it.configuration } }
    val currentConfig = configs.getOrNull(selectedIndex)

    val smsGranted = component.rememberOnResumeState { ctx -> ctx.appGraph.smsPermissionChecker.isSmsGranted() }
    val canFinish = riskAccepted && smsGranted

    val pagerState = rememberPagerState(
        initialPage = selectedIndex,
        pageCount = { pagesState.items.size },
    )

    LaunchedEffect(selectedIndex) {
        if (pagerState.currentPage != selectedIndex) {
            pagerState.animateScrollToPage(selectedIndex)
        }
    }

    LaunchedEffect(pagerState.settledPage) {
        if (pagerState.settledPage != selectedIndex) {
            component.jumpTo(pagerState.settledPage)
        }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(Background)
            .statusBarsPadding()
    ) {
        Column(modifier = Modifier.fillMaxSize()) {
            PermissionsNavBar(
                configs = configs,
                selectedIndex = selectedIndex,
                onBack = component::goBack,
                onJump = component::jumpTo,
            )

            HorizontalPager(
                state = pagerState,
                modifier = Modifier.weight(1f),
                beyondViewportPageCount = 1,
                userScrollEnabled = false,
            ) { pageIndex ->
                val child = pagesState.items.getOrNull(pageIndex)?.instance
                if (child != null) {
                    PageContent(child, canFinish)
                }
            }

            PermissionsFooter(
                config = currentConfig,
                riskAccepted = riskAccepted,
                canFinish = canFinish,
                onNext = component::goNext,
                onFinish = component::finish,
            )
        }
    }
}

@Composable
private fun PageContent(child: PermissionsComponent.Child, canFinish: Boolean) {
    when (child) {
        is PermissionsComponent.Child.Risk -> RiskScreen(child.component)
        is PermissionsComponent.Child.Sms -> PermissionScreen(
            component = child.component,
            permissions = arrayOf(Manifest.permission.SEND_SMS, Manifest.permission.RECEIVE_SMS),
            icon = { Text("💬", fontSize = 22.sp) },
            tag = "Обязательное условие",
            title = "Доступ к SMS",
            description = "Без этого разрешения приложение неработоспособно — оно не сможет читать входящие и отправлять исходящие сообщения.",
            actionLabel = "Разрешить доступ к SMS",
            headerExtra = {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(Accent.copy(alpha = 0.06f))
                        .border(1.dp, Accent.copy(alpha = 0.25f), RoundedCornerShape(10.dp))
                        .padding(12.dp),
                    horizontalArrangement = Arrangement.spacedBy(9.dp),
                ) {
                    Text("⚠", fontSize = 13.sp, color = Accent)
                    Text(
                        "Это не опция, а необходимое условие для завершения настройки.",
                        fontSize = 12.5.sp,
                        fontWeight = FontWeight.W600,
                        color = TextPrimary,
                        lineHeight = 18.sp,
                    )
                }
            },
        )
        is PermissionsComponent.Child.Phone -> PermissionScreen(
            component = child.component,
            permissions = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O)
                arrayOf(Manifest.permission.READ_PHONE_STATE, Manifest.permission.READ_PHONE_NUMBERS)
            else
                arrayOf(Manifest.permission.READ_PHONE_STATE),
            icon = { Text("📞", fontSize = 22.sp) },
            tag = "Опционально",
            title = "Телефон",
            description = "Нужно для определения количества SIM-карт, их номеров и выбора конкретной SIM для отправки сообщений.",
            actionLabel = "Разрешить доступ к телефону",
            consequence = "выбор SIM в настройках будет недоступен — используется SIM по умолчанию системы, а привязка SIM к серверу будет менее точной.",
        )
        is PermissionsComponent.Child.Notifications -> PermissionScreen(
            component = child.component,
            permissions = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU)
                arrayOf(Manifest.permission.POST_NOTIFICATIONS) else emptyArray(),
            icon = { Text("🔔", fontSize = 22.sp) },
            tag = "Опционально",
            title = "Уведомления",
            description = "Статус фоновой работы будет отображаться в шторке уведомлений без необходимости открывать приложение.",
            actionLabel = "Разрешить уведомления",
            consequence = "статус online / offline будет виден только внутри приложения.",
        )
        is PermissionsComponent.Child.Default -> DefaultScreen(child.component)
        is PermissionsComponent.Child.Review -> ReviewScreen(child.component, canFinish)
    }
}

@Composable
private fun PermissionsNavBar(
    configs: List<PermissionsComponent.Config>,
    selectedIndex: Int,
    onBack: () -> Unit,
    onJump: (Int) -> Unit,
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 18.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        Box(
            modifier = Modifier
                .size(36.dp)
                .clip(CircleShape)
                .background(Surface)
                .border(1.dp, Border, CircleShape)
                .clickable(onClick = onBack),
            contentAlignment = Alignment.Center,
        ) {
            if (selectedIndex > 0) {
                ChevronRightIcon(size = 16.dp, color = TextSecondary)
            } else {
                Text("×", fontSize = 18.sp, color = TextSecondary, fontWeight = FontWeight.W300)
            }
        }

        Row(modifier = Modifier.weight(1f), horizontalArrangement = Arrangement.spacedBy(5.dp)) {
            configs.forEachIndexed { idx, config ->
                val isCurrent = idx == selectedIndex
                val isDone = idx < selectedIndex
                Box(
                    modifier = Modifier
                        .weight(1f)
                        .height(34.dp)
                        .clip(RoundedCornerShape(9.dp))
                        .background(if (isCurrent) Accent.copy(alpha = 0.1f) else Background)
                        .border(1.dp, if (isCurrent) Accent.copy(alpha = 0.5f) else Border, RoundedCornerShape(9.dp))
                        .clickable { onJump(idx) },
                    contentAlignment = Alignment.Center,
                ) {
                    val label = when (config) {
                        PermissionsComponent.Config.Risk -> "🛡"
                        PermissionsComponent.Config.Sms -> "💬"
                        PermissionsComponent.Config.Phone -> "📞"
                        PermissionsComponent.Config.Notifications -> "🔔"
                        PermissionsComponent.Config.Default -> "★"
                        PermissionsComponent.Config.Review -> "✓"
                    }
                    Text(
                        label,
                        fontSize = 14.sp,
                        color = if (isCurrent) Accent else if (isDone) TextSecondary else TextMuted,
                    )
                }
            }
        }

        Text(
            "${selectedIndex + 1}/${configs.size}",
            fontSize = 11.sp,
            fontWeight = FontWeight.W800,
            color = TextMuted,
            modifier = Modifier.width(34.dp),
            textAlign = TextAlign.End,
        )
    }
}

@Composable
private fun PermissionsFooter(
    config: PermissionsComponent.Config?,
    riskAccepted: Boolean,
    canFinish: Boolean,
    onNext: () -> Unit,
    onFinish: () -> Unit,
) {
    val interactionSource = remember { MutableInteractionSource() }
    val pressed by interactionSource.collectIsPressedAsState()
    val scale by animateFloatAsState(if (pressed) 0.98f else 1f, tween(50), label = "btn")

    Box(modifier = Modifier.padding(horizontal = 22.dp, vertical = 20.dp)) {
        if (config is PermissionsComponent.Config.Review) {
            Button(
                onClick = { if (canFinish) onFinish() },
                enabled = canFinish,
                interactionSource = interactionSource,
                modifier = Modifier.fillMaxWidth().height(52.dp).graphicsLayer(scaleX = scale, scaleY = scale),
                shape = RoundedCornerShape(10.dp),
                colors = ButtonDefaults.buttonColors(
                    containerColor = TextPrimary,
                    contentColor = Background,
                    disabledContainerColor = TextPrimary.copy(alpha = 0.35f),
                    disabledContentColor = Background.copy(alpha = 0.35f),
                ),
            ) {
                Text("Готово", fontSize = 15.sp, fontWeight = FontWeight.W700, letterSpacing = (-0.15).sp)
            }
        } else {
            val disabled = config is PermissionsComponent.Config.Risk && !riskAccepted
            Button(
                onClick = { if (!disabled) onNext() },
                enabled = !disabled,
                interactionSource = interactionSource,
                modifier = Modifier.fillMaxWidth().height(52.dp).graphicsLayer(scaleX = scale, scaleY = scale),
                shape = RoundedCornerShape(10.dp),
                colors = ButtonDefaults.buttonColors(
                    containerColor = TextPrimary,
                    contentColor = Background,
                    disabledContainerColor = TextPrimary.copy(alpha = 0.35f),
                    disabledContentColor = Background.copy(alpha = 0.35f),
                ),
            ) {
                Text(
                    if (config is PermissionsComponent.Config.Risk) "Принять и продолжить" else "Далее",
                    fontSize = 15.sp,
                    fontWeight = FontWeight.W700,
                    letterSpacing = (-0.15).sp,
                )
            }
        }
    }
}
