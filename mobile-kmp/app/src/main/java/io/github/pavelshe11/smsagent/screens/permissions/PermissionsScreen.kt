package io.github.pavelshe11.smsagent.screens.permissions

import android.Manifest
import android.os.Build
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.rounded.ArrowForward
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material.icons.outlined.BatteryChargingFull
import androidx.compose.material.icons.outlined.Notifications
import androidx.compose.material.icons.outlined.Phone
import androidx.compose.material.icons.outlined.Shield
import androidx.compose.material.icons.outlined.Sms
import androidx.compose.material.icons.outlined.StarBorder
import androidx.compose.material.icons.outlined.WarningAmber
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.PrimaryTabRow
import androidx.compose.material3.Tab
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.DialogWindowProvider
import androidx.core.view.WindowCompat
import com.arkivanov.decompose.extensions.compose.subscribeAsState
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.ui.compose.CtaButton
import io.github.pavelshe11.smsagent.ui.compose.ToneCallout
import io.github.pavelshe11.smsagent.ui.compose.rememberOnResumeState
import io.github.pavelshe11.smsagent.ui.theme.muted

@Composable
fun PermissionsScreen(component: PermissionsComponent) {
    val view = LocalView.current
    SideEffect {
        val window = (view.parent as? DialogWindowProvider)?.window
        if (window != null) {
            WindowCompat.getInsetsController(window, window.decorView).apply {
                isAppearanceLightStatusBars = false
                isAppearanceLightNavigationBars = false
            }
        }
    }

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
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding()
    ) {
        Column(modifier = Modifier.fillMaxSize()) {
            PermissionsNavBar(
                configs = configs,
                selectedIndex = selectedIndex,
                onClose = component::finish,
                onJump = component::jumpTo,
            )

            HorizontalPager(
                state = pagerState,
                modifier = Modifier.weight(1f),
                beyondViewportPageCount = 1,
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
            icon = Icons.Outlined.Sms,
            tag = stringResource(R.string.permissions_required),
            title = stringResource(R.string.permissions_sms_title),
            description = stringResource(R.string.permissions_sms_description),
            actionLabel = stringResource(R.string.permissions_sms_action),
            headerExtra = {
                val accent = MaterialTheme.colorScheme.primary
                ToneCallout(tone = accent) {
                    Icon(Icons.Outlined.WarningAmber, contentDescription = null, tint = accent, modifier = Modifier.size(15.dp))
                    Text(
                        stringResource(R.string.permissions_sms_required),
                        style = MaterialTheme.typography.bodySmall,
                        fontWeight = FontWeight.W600,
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
            icon = Icons.Outlined.Phone,
            tag = stringResource(R.string.permissions_optional),
            title = stringResource(R.string.permissions_phone_title),
            description = stringResource(R.string.permissions_phone_description),
            actionLabel = stringResource(R.string.permissions_phone_action),
            consequence = stringResource(R.string.permissions_phone_consequence),
        )
        is PermissionsComponent.Child.Notifications -> PermissionScreen(
            component = child.component,
            permissions = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU)
                arrayOf(Manifest.permission.POST_NOTIFICATIONS) else emptyArray(),
            icon = Icons.Outlined.Notifications,
            tag = stringResource(R.string.permissions_optional),
            title = stringResource(R.string.permissions_notifications_title),
            description = stringResource(R.string.permissions_notifications_description),
            actionLabel = stringResource(R.string.permissions_notifications_action),
            consequence = stringResource(R.string.permissions_notifications_consequence),
        )
        is PermissionsComponent.Child.Default -> DefaultScreen(child.component)
        is PermissionsComponent.Child.Background -> BackgroundScreen(child.component)
        is PermissionsComponent.Child.Review -> ReviewScreen(child.component, canFinish)
    }
}

/** Счётчик, вкладки шагов и кнопка закрытия мастера. */
@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
internal fun PermissionsNavBar(
    configs: List<PermissionsComponent.Config>,
    selectedIndex: Int,
    onClose: () -> Unit,
    onJump: (Int) -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    Row(
        modifier = Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        // Ширина 48dp — как у IconButton справа: вкладки остаются по центру между краями.
        Text(
            stringResource(R.string.permissions_progress, selectedIndex + 1, configs.size),
            style = MaterialTheme.typography.labelMedium,
            color = colors.muted,
            textAlign = TextAlign.Center,
            modifier = Modifier.width(48.dp),
        )

        val tabWidth = 48.dp
        Box(Modifier.weight(1f), contentAlignment = Alignment.Center) {
            Box(Modifier.horizontalScroll(rememberScrollState())) {
                PrimaryTabRow(
                    selectedTabIndex = selectedIndex,
                    modifier = Modifier.width(tabWidth * configs.size),
                    containerColor = Color.Transparent,
                    divider = {},
                ) {
                    configs.forEachIndexed { index, config ->
                        val requester = remember(config) { BringIntoViewRequester() }
                        val selected = index == selectedIndex
                        LaunchedEffect(requester, selected) {
                            if (selected) requester.bringIntoView()
                        }
                        Tab(
                            modifier = Modifier.width(tabWidth).bringIntoViewRequester(requester),
                            selected = selected,
                            onClick = { onJump(index) },
                            icon = { Icon(config.icon(), contentDescription = stringResource(config.labelRes()), modifier = Modifier.size(20.dp)) },
                            selectedContentColor = colors.primary,
                            unselectedContentColor = if (index < selectedIndex) colors.onSurfaceVariant else colors.muted,
                        )
                    }
                }
            }
        }

        IconButton(onClick = onClose) {
            Icon(imageVector = Icons.Rounded.Close, contentDescription = stringResource(R.string.permissions_close))
        }
    }
}

private fun PermissionsComponent.Config.icon(): ImageVector = when (this) {
    PermissionsComponent.Config.Risk -> Icons.Outlined.Shield
    PermissionsComponent.Config.Sms -> Icons.Outlined.Sms
    PermissionsComponent.Config.Phone -> Icons.Outlined.Phone
    PermissionsComponent.Config.Notifications -> Icons.Outlined.Notifications
    PermissionsComponent.Config.Default -> Icons.Outlined.StarBorder
    PermissionsComponent.Config.Background -> Icons.Outlined.BatteryChargingFull
    PermissionsComponent.Config.Review -> Icons.Rounded.Check
}

private fun PermissionsComponent.Config.labelRes(): Int = when (this) {
    PermissionsComponent.Config.Risk -> R.string.permissions_risk_tab
    PermissionsComponent.Config.Sms -> R.string.permissions_sms_tab
    PermissionsComponent.Config.Phone -> R.string.permissions_phone_title
    PermissionsComponent.Config.Notifications -> R.string.permissions_notifications_title
    PermissionsComponent.Config.Default -> R.string.permissions_default_tab
    PermissionsComponent.Config.Background -> R.string.permissions_background_title
    PermissionsComponent.Config.Review -> R.string.permissions_review_tab
}

@Composable
private fun PermissionsFooter(
    config: PermissionsComponent.Config?,
    riskAccepted: Boolean,
    canFinish: Boolean,
    onNext: () -> Unit,
    onFinish: () -> Unit,
) {
    Box(modifier = Modifier.padding(horizontal = 22.dp, vertical = 20.dp)) {
        if (config is PermissionsComponent.Config.Review) {
            CtaButton(onClick = onFinish, enabled = canFinish, modifier = Modifier.fillMaxWidth()) {
                Icon(Icons.Rounded.Check, contentDescription = null, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(8.dp))
                Text(stringResource(R.string.permissions_done))
            }
        } else {
            val isRisk = config is PermissionsComponent.Config.Risk
            CtaButton(onClick = onNext, enabled = !(isRisk && !riskAccepted), modifier = Modifier.fillMaxWidth()) {
                Text(if (isRisk) stringResource(R.string.permissions_accept_continue) else stringResource(R.string.permissions_next))
                Spacer(Modifier.width(8.dp))
                Icon(Icons.AutoMirrored.Rounded.ArrowForward, contentDescription = null, modifier = Modifier.size(18.dp))
            }
        }
    }
}
