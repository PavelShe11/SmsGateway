package io.github.pavelshe11.smsagent.screens.queue

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.rounded.ArrowDownward
import androidx.compose.material.icons.rounded.ArrowUpward
import androidx.compose.material.icons.rounded.Check
import androidx.compose.material.icons.rounded.ChevronRight
import androidx.compose.material.icons.rounded.Close
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Badge
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButtonDefaults
import androidx.compose.material3.ListItem
import androidx.compose.material3.ListItemDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedIconButton
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import com.arkivanov.decompose.extensions.compose.subscribeAsState
import io.github.pavelshe11.smsagent.data.PendingIncomingSms
import io.github.pavelshe11.smsagent.data.PendingSmsStatus
import io.github.pavelshe11.smsagent.data.SmsStatus
import io.github.pavelshe11.smsagent.ui.compose.StatusPill
import io.github.pavelshe11.smsagent.ui.compose.ToneCallout
import io.github.pavelshe11.smsagent.ui.theme.extendedColors
import io.github.pavelshe11.smsagent.ui.theme.muted
import kotlinx.coroutines.launch
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun QueueSheet(component: QueueComponent) {
    val colors = MaterialTheme.colorScheme
    val outgoingQueue by component.outgoingQueue.collectAsState()
    val incomingQueue by component.incomingQueue.collectAsState()
    val isConnected by component.isConnected.collectAsState()
    val detailSlot by component.detailSheet.subscribeAsState()
    var incomingSelected by remember { mutableStateOf<PendingIncomingSms?>(null) }
    val sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)

    val tabs = QueueComponent.QueueTab.entries
    val pagerState = rememberPagerState(
        initialPage = component.initialTab.ordinal,
        pageCount = { tabs.size },
    )
    val pagerScope = rememberCoroutineScope()
    // targetPage, а не currentPage: шапка и переключатель перекрашиваются сразу,
    // как только свайп определился с направлением, а не после докрутки страницы.
    val activeTab = tabs[pagerState.targetPage]

    ModalBottomSheet(
        onDismissRequest = component.onClose,
        sheetState = sheetState,
        containerColor = colors.background,
        dragHandle = null,
    ) {
        val activeCount = if (activeTab == QueueComponent.QueueTab.OUTGOING) outgoingQueue.size else incomingQueue.size

        Column(modifier = Modifier.fillMaxSize().statusBarsPadding()) {
            QueueHeader(tab = activeTab, count = activeCount, onClose = component.onClose)

            QueueDirectionSwitch(
                activeTab = activeTab,
                outgoingCount = outgoingQueue.size,
                incomingCount = incomingQueue.size,
                onSelect = { tab -> pagerScope.launch { pagerState.animateScrollToPage(tab.ordinal) } },
                modifier = Modifier.padding(start = 22.dp, end = 22.dp, bottom = 12.dp),
            )

            HorizontalDivider()
            DirectionNote(activeTab)
            HorizontalDivider()

            // Без соединения очередь перестаёт таять — называем причину, иначе экран выглядит зависшим.
            if (!isConnected && activeCount > 0) {
                OfflineBanner()
                HorizontalDivider()
            }

            HorizontalPager(state = pagerState, modifier = Modifier.fillMaxSize()) { page ->
                when (tabs[page]) {
                    QueueComponent.QueueTab.OUTGOING -> OutgoingQueueList(outgoingQueue, onClick = component::showDetail)
                    QueueComponent.QueueTab.INCOMING -> IncomingQueueList(incomingQueue, onClick = { incomingSelected = it })
                }
            }
        }

        detailSlot.child?.instance?.also { detail -> OutgoingSmsDialog(detail.item, onClose = detail.onClose) }
        incomingSelected?.also { item -> IncomingSmsDialog(item, onClose = { incomingSelected = null }) }
    }
}

@Composable
private fun OfflineBanner() {
    val warning = MaterialTheme.extendedColors.warning
    Text(
        "Нет подключения — записи уйдут на сервер только после подключения",
        style = MaterialTheme.typography.bodySmall,
        fontWeight = FontWeight.W600,
        color = warning,
        modifier = Modifier
            .fillMaxWidth()
            .background(warning.copy(alpha = 0.12f))
            .padding(horizontal = 22.dp, vertical = 9.dp),
    )
}

@Composable
private fun OutgoingQueueList(queue: List<PendingSmsStatus>, onClick: (PendingSmsStatus) -> Unit) {
    if (queue.isEmpty()) {
        QueueEmptyState("Нет исходящих")
        return
    }
    LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(horizontal = 6.dp)) {
        items(queue, key = { it.smsId }) { item ->
            QueueRow(
                tab = QueueComponent.QueueTab.OUTGOING,
                phone = item.phone,
                idChip = item.smsId.take(8),
                text = item.text.ifEmpty { "отчёт о доставке" },
                status = item.status.style(),
                age = formatAge(item.createdAt),
                onClick = { onClick(item) },
                modifier = Modifier.animateItem(),
            )
        }
    }
}

@Composable
private fun IncomingQueueList(queue: List<PendingIncomingSms>, onClick: (PendingIncomingSms) -> Unit) {
    if (queue.isEmpty()) {
        QueueEmptyState("Нет входящих")
        return
    }
    LazyColumn(modifier = Modifier.fillMaxSize(), contentPadding = PaddingValues(horizontal = 6.dp)) {
        // Без key: у PendingIncomingSms нет id, а телефон+текст не уникальны —
        // один и тот же отправитель законно шлёт одинаковый текст дважды,
        // и такой ключ роняет LazyColumn. Идентичность здесь — позиция в очереди.
        items(queue) { item ->
            QueueRow(
                tab = QueueComponent.QueueTab.INCOMING,
                phone = item.correspondentPhoneNumber,
                idChip = null,
                text = item.message,
                // Единственное состояние входящей в очереди: получена, ждёт передачи на сервер.
                status = StatusStyle("Получено", MaterialTheme.extendedColors.warning, pulse = true),
                age = null,
                onClick = { onClick(item) },
                modifier = Modifier.animateItem(),
            )
        }
    }
}

@Composable
private fun OutgoingSmsDialog(item: PendingSmsStatus, onClose: () -> Unit) {
    SmsDetailDialog(
        tab = QueueComponent.QueueTab.OUTGOING,
        status = item.status.style(),
        phone = item.phone,
        message = item.text.ifEmpty { "отчёт о доставке" },
        smsId = item.smsId,
        error = item.error?.takeIf { item.status.isError },
        onClose = onClose,
    )
}

@Composable
private fun IncomingSmsDialog(item: PendingIncomingSms, onClose: () -> Unit) {
    SmsDetailDialog(
        tab = QueueComponent.QueueTab.INCOMING,
        status = StatusStyle("Получено", MaterialTheme.extendedColors.warning, pulse = false),
        phone = item.correspondentPhoneNumber,
        message = item.message,
        smsId = null,
        error = null,
        onClose = onClose,
    )
}

@Composable
private fun QueueHeader(tab: QueueComponent.QueueTab, count: Int, onClose: () -> Unit) {
    val colors = MaterialTheme.colorScheme
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .padding(start = 22.dp, end = 22.dp, top = 6.dp, bottom = 14.dp),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalAlignment = Alignment.Top,
    ) {
        Column {
            Text(
                if (tab == QueueComponent.QueueTab.OUTGOING) "ОЧЕРЕДЬ · ИСХОДЯЩИЕ" else "ОЧЕРЕДЬ · ВХОДЯЩИЕ",
                style = MaterialTheme.typography.labelSmall,
                color = colors.muted,
                modifier = Modifier.padding(bottom = 4.dp),
            )
            Row(verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Text(
                    count.toString(),
                    style = MaterialTheme.typography.displayMedium,
                    color = if (count > 0) tab.tint() else colors.onSurfaceVariant,
                )
                Text(
                    "SMS",
                    style = MaterialTheme.typography.titleSmall,
                    color = colors.onSurfaceVariant,
                    modifier = Modifier.padding(bottom = 4.dp),
                )
            }
        }
        OutlinedIconButton(
            onClick = onClose,
            border = BorderStroke(1.dp, colors.outlineVariant),
            colors = IconButtonDefaults.outlinedIconButtonColors(
                containerColor = colors.surface,
                contentColor = colors.onSurfaceVariant,
            ),
        ) {
            Icon(Icons.Rounded.Close, contentDescription = "Закрыть", modifier = Modifier.size(18.dp))
        }
    }
}

@Composable
private fun QueueDirectionSwitch(
    activeTab: QueueComponent.QueueTab,
    outgoingCount: Int,
    incomingCount: Int,
    onSelect: (QueueComponent.QueueTab) -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = MaterialTheme.colorScheme
    val tabs = QueueComponent.QueueTab.entries
    SingleChoiceSegmentedButtonRow(modifier = modifier.fillMaxWidth()) {
        tabs.forEachIndexed { index, tab ->
            val active = tab == activeTab
            val tint = tab.tint()
            val count = if (tab == QueueComponent.QueueTab.OUTGOING) outgoingCount else incomingCount
            SegmentedButton(
                selected = active,
                onClick = { onSelect(tab) },
                shape = SegmentedButtonDefaults.itemShape(index, tabs.size, MaterialTheme.shapes.small),
                colors = SegmentedButtonDefaults.colors(inactiveContentColor = colors.onSurfaceVariant),
                icon = {
                    Icon(
                        imageVector = tab.icon(),
                        contentDescription = null,
                        tint = if (active) tint else colors.muted,
                        modifier = Modifier.size(SegmentedButtonDefaults.IconSize),
                    )
                },
            ) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                    Text(tab.label())
                    Badge(
                        containerColor = if (active) tint.copy(alpha = 0.133f) else colors.surfaceContainerHighest,
                        contentColor = if (active) tint else colors.onSurfaceVariant,
                    ) { Text(count.toString()) }
                }
            }
        }
    }
}

/** Пояснение направления — что именно происходит с этими SMS. */
@Composable
private fun DirectionNote(tab: QueueComponent.QueueTab) {
    Surface(modifier = Modifier.fillMaxWidth(), color = MaterialTheme.colorScheme.surface) {
        Row(
            modifier = Modifier.padding(horizontal = 22.dp, vertical = 9.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(7.dp),
        ) {
            Icon(tab.icon(), contentDescription = null, tint = tab.tint(), modifier = Modifier.size(12.dp))
            Text(
                if (tab == QueueComponent.QueueTab.OUTGOING) "Отправка с устройства" else "Передача на сервер",
                style = MaterialTheme.typography.bodySmall,
                fontWeight = FontWeight.W600,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun QueueEmptyState(label: String) {
    val muted = MaterialTheme.colorScheme.muted
    Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
        Column(horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Icon(Icons.Rounded.Check, contentDescription = null, tint = muted, modifier = Modifier.size(32.dp))
            Text(label, style = MaterialTheme.typography.titleSmall, color = muted)
        }
    }
}

/** Строка очереди; исходящие и входящие различаются только данными, не раскладкой. */
@Composable
private fun QueueRow(
    tab: QueueComponent.QueueTab,
    phone: String,
    idChip: String?,
    text: String,
    status: StatusStyle,
    age: String?,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val colors = MaterialTheme.colorScheme
    Column(modifier) {
        ListItem(
            modifier = Modifier.clickable(onClick = onClick),
            colors = ListItemDefaults.colors(containerColor = Color.Transparent),
            headlineContent = {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Icon(tab.icon(), contentDescription = null, tint = tab.tint(), modifier = Modifier.size(14.dp))
                    Text(
                        phone.ifEmpty { "—" },
                        style = MaterialTheme.typography.bodyLarge,
                        fontWeight = FontWeight.W700,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    if (idChip != null) {
                        Text(
                            "#$idChip",
                            style = MaterialTheme.typography.labelSmall,
                            fontFamily = FontFamily.Monospace,
                            color = colors.muted,
                        )
                    }
                }
            },
            supportingContent = {
                Column {
                    Text(text, style = MaterialTheme.typography.bodySmall, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Row(
                        modifier = Modifier.fillMaxWidth().padding(top = 10.dp),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        StatusPill(label = status.label, tone = status.tone, pulse = status.pulse)
                        if (age != null) {
                            Text(age, style = MaterialTheme.typography.bodySmall, color = colors.muted)
                        }
                    }
                }
            },
            trailingContent = {
                Icon(Icons.Rounded.ChevronRight, contentDescription = null, tint = colors.muted)
            },
        )
        HorizontalDivider()
    }
}

/** Карточка SMS: одна для исходящих и входящих, у входящих нет id и текста ошибки. */
@Composable
private fun SmsDetailDialog(
    tab: QueueComponent.QueueTab,
    status: StatusStyle,
    phone: String,
    message: String,
    smsId: String?,
    error: String?,
    onClose: () -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    AlertDialog(
        onDismissRequest = onClose,
        title = {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Icon(tab.icon(), contentDescription = null, tint = tab.tint(), modifier = Modifier.size(16.dp))
                Text(
                    if (tab == QueueComponent.QueueTab.OUTGOING) "Исходящее SMS" else "Входящее SMS",
                    style = MaterialTheme.typography.titleSmall,
                )
            }
        },
        text = {
            Column(
                modifier = Modifier.verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                DetailSection("Статус") { StatusPill(label = status.label, tone = status.tone) }
                DetailSection(if (tab == QueueComponent.QueueTab.OUTGOING) "Получатель" else "Отправитель") {
                    Text(
                        phone.ifEmpty { "—" },
                        style = MaterialTheme.typography.bodyLarge,
                        fontWeight = FontWeight.W700,
                        fontFamily = FontFamily.Monospace,
                        color = colors.onSurface,
                    )
                }
                DetailSection("Сообщение") {
                    Surface(
                        modifier = Modifier.fillMaxWidth(),
                        shape = MaterialTheme.shapes.small,
                        color = colors.background,
                        border = BorderStroke(1.dp, colors.outlineVariant),
                    ) {
                        Text(
                            message,
                            style = MaterialTheme.typography.bodyMedium,
                            color = colors.onSurface,
                            modifier = Modifier.padding(horizontal = 13.dp, vertical = 11.dp),
                        )
                    }
                }
                if (smsId != null) {
                    DetailSection("ID сообщения") {
                        Text(
                            smsId,
                            style = MaterialTheme.typography.bodySmall,
                            fontWeight = FontWeight.W600,
                            fontFamily = FontFamily.Monospace,
                            color = colors.onSurface,
                        )
                    }
                }
                if (error != null) {
                    ToneCallout(tone = colors.error) {
                        Column(verticalArrangement = Arrangement.spacedBy(7.dp)) {
                            Text("ТЕКСТ ОШИБКИ", style = MaterialTheme.typography.labelSmall, color = colors.error)
                            Text(error, style = MaterialTheme.typography.bodyMedium, color = colors.onSurface)
                        }
                    }
                }
            }
        },
        confirmButton = { TextButton(onClick = onClose) { Text("Закрыть") } },
    )
}

@Composable
private fun DetailSection(label: String, content: @Composable () -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(label.uppercase(), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.muted)
        content()
    }
}

private data class StatusStyle(val label: String, val tone: Color, val pulse: Boolean = false)

@Composable
private fun SmsStatus.style(): StatusStyle {
    val colors = MaterialTheme.colorScheme
    val extended = MaterialTheme.extendedColors
    return when (this) {
        SmsStatus.PROCESSING     -> StatusStyle("В ожидании", extended.warning, pulse = true)
        SmsStatus.SENT           -> StatusStyle("Отправлено", colors.onSurfaceVariant)
        SmsStatus.DELIVERED      -> StatusStyle("Доставлено", extended.success)
        SmsStatus.SEND_ERROR     -> StatusStyle("Ошибка отправки", colors.error)
        SmsStatus.DELIVERY_ERROR -> StatusStyle("Ошибка доставки", colors.error)
    }
}

private fun QueueComponent.QueueTab.label(): String = when (this) {
    QueueComponent.QueueTab.OUTGOING -> "Исходящие"
    QueueComponent.QueueTab.INCOMING -> "Входящие"
}

private fun QueueComponent.QueueTab.icon(): ImageVector = when (this) {
    QueueComponent.QueueTab.OUTGOING -> Icons.Rounded.ArrowUpward
    QueueComponent.QueueTab.INCOMING -> Icons.Rounded.ArrowDownward
}

/** Исходящие — акцент, входящие — info (tertiary): как «Исходящие» / «Входящие» на главной. */
@Composable
private fun QueueComponent.QueueTab.tint(): Color = when (this) {
    QueueComponent.QueueTab.OUTGOING -> MaterialTheme.colorScheme.primary
    QueueComponent.QueueTab.INCOMING -> MaterialTheme.colorScheme.tertiary
}

private fun formatAge(createdAt: Long): String {
    val diff = System.currentTimeMillis() - createdAt
    val minutes = diff / 60_000
    return when {
        minutes < 1  -> "только что"
        minutes < 60 -> "$minutes мин"
        else         -> SimpleDateFormat("HH:mm", Locale.getDefault()).format(Date(createdAt))
    }
}
