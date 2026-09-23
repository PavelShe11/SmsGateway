package io.github.pavelshe11.smsagent.screens.queue

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.pager.HorizontalPager
import androidx.compose.foundation.pager.rememberPagerState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.material3.Text
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import com.arkivanov.decompose.extensions.compose.subscribeAsState
import io.github.pavelshe11.smsagent.data.PendingIncomingSms
import io.github.pavelshe11.smsagent.data.PendingSmsStatus
import io.github.pavelshe11.smsagent.data.SmsStatus
import io.github.pavelshe11.smsagent.screens.settings.CheckIcon
import io.github.pavelshe11.smsagent.ui.theme.*
import kotlinx.coroutines.launch
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun QueueSheet(component: QueueComponent) {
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
        containerColor = Background,
        tonalElevation = 0.dp,
        shape = RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp),
        dragHandle = null,
    ) {
        val isOutgoing = activeTab == QueueComponent.QueueTab.OUTGOING
        val tint = if (isOutgoing) Accent else Incoming
        val activeCount = if (isOutgoing) outgoingQueue.size else incomingQueue.size

        Column(modifier = Modifier.fillMaxSize().statusBarsPadding()) {
            // Header
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(start = 22.dp, end = 22.dp, top = 6.dp, bottom = 14.dp),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.Top,
            ) {
                Column {
                    Text(
                        if (isOutgoing) "ОЧЕРЕДЬ · ИСХОДЯЩИЕ" else "ОЧЕРЕДЬ · ВХОДЯЩИЕ",
                        fontSize = 11.sp,
                        fontWeight = FontWeight.W700,
                        letterSpacing = 0.08.sp,
                        color = TextMuted,
                        modifier = Modifier.padding(bottom = 4.dp),
                    )
                    Row(
                        verticalAlignment = Alignment.Bottom,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        Text(
                            activeCount.toString(),
                            fontSize = 34.sp,
                            fontWeight = FontWeight.W900,
                            letterSpacing = (-1.36).sp,
                            color = if (activeCount > 0) tint else TextSecondary,
                        )
                        Text(
                            "SMS",
                            fontSize = 15.sp,
                            fontWeight = FontWeight.W700,
                            color = TextSecondary,
                            modifier = Modifier.padding(bottom = 4.dp),
                        )
                    }
                }
                Box(
                    modifier = Modifier
                        .size(38.dp)
                        .clip(CircleShape)
                        .background(Surface)
                        .border(1.dp, Border, CircleShape)
                        .clickable(onClick = component.onClose),
                    contentAlignment = Alignment.Center,
                ) {
                    CloseIcon(size = 15.dp, color = TextSecondary)
                }
            }

            QueueTabSwitcher(
                activeTab = activeTab,
                outgoingCount = outgoingQueue.size,
                incomingCount = incomingQueue.size,
                onSelect = { tab -> pagerScope.launch { pagerState.animateScrollToPage(tab.ordinal) } },
                modifier = Modifier.padding(start = 22.dp, end = 22.dp, bottom = 12.dp),
            )

            HorizontalDivider(color = Border, thickness = 1.dp)

            // Пояснение направления — что именно происходит с этими SMS.
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .background(Surface)
                    .padding(horizontal = 22.dp, vertical = 9.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(7.dp),
            ) {
                DirectionIcon(tab = activeTab, size = 12.dp, color = tint)
                Text(
                    if (isOutgoing) "Отправка с устройства" else "Передача на сервер",
                    fontSize = 11.sp,
                    fontWeight = FontWeight.W600,
                    color = TextSecondary,
                )
            }
            HorizontalDivider(color = Border, thickness = 1.dp)

            // Без соединения очередь перестаёт таять — называем причину, иначе экран выглядит зависшим.
            if (!isConnected && activeCount > 0) {
                Text(
                    "Нет подключения — записи уйдут на сервер только после подключения",
                    fontSize = 11.sp,
                    fontWeight = FontWeight.W600,
                    color = Warning,
                    modifier = Modifier
                        .fillMaxWidth()
                        .background(Warning.copy(alpha = 0.12f))
                        .padding(horizontal = 22.dp, vertical = 9.dp),
                )
                HorizontalDivider(color = Border, thickness = 1.dp)
            }

            HorizontalPager(state = pagerState, modifier = Modifier.fillMaxSize()) { page ->
                when (tabs[page]) {
                    QueueComponent.QueueTab.OUTGOING -> if (outgoingQueue.isEmpty()) {
                        QueueEmptyState("Нет исходящих")
                    } else {
                        LazyColumn(
                            modifier = Modifier.fillMaxSize(),
                            contentPadding = PaddingValues(horizontal = 22.dp, vertical = 0.dp),
                        ) {
                            items(outgoingQueue, key = { it.smsId }) { item ->
                                QueueItemRow(
                                    item = item,
                                    modifier = Modifier.animateItem(),
                                    onClick = { component.showDetail(item) },
                                )
                            }
                        }
                    }

                    QueueComponent.QueueTab.INCOMING -> if (incomingQueue.isEmpty()) {
                        QueueEmptyState("Нет входящих")
                    } else {
                        LazyColumn(
                            modifier = Modifier.fillMaxSize(),
                            contentPadding = PaddingValues(horizontal = 22.dp, vertical = 0.dp),
                        ) {
                            // Без key: у PendingIncomingSms нет id, а телефон+текст не уникальны —
                            // один и тот же отправитель законно шлёт одинаковый текст дважды,
                            // и такой ключ роняет LazyColumn. Идентичность здесь — позиция в очереди.
                            items(incomingQueue) { item ->
                                IncomingItemRow(
                                    item = item,
                                    modifier = Modifier.animateItem(),
                                    onClick = { incomingSelected = item },
                                )
                            }
                        }
                    }
                }
            }
        }

        detailSlot.child?.instance?.also { detail ->
            QueueDetail(item = detail.item, onClose = detail.onClose)
        }
        incomingSelected?.also { item ->
            IncomingDetail(item = item, onClose = { incomingSelected = null })
        }
    }
}

@Composable
private fun QueueEmptyState(label: String) {
    Box(
        modifier = Modifier.fillMaxSize(),
        contentAlignment = Alignment.Center,
    ) {
        Column(
            horizontalAlignment = Alignment.CenterHorizontally,
            verticalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            CheckIcon(size = 32.dp, color = TextMuted)
            Text(label, fontSize = 15.sp, fontWeight = FontWeight.W700, color = TextMuted)
        }
    }
}

@Composable
private fun QueueTabSwitcher(
    activeTab: QueueComponent.QueueTab,
    outgoingCount: Int,
    incomingCount: Int,
    onSelect: (QueueComponent.QueueTab) -> Unit,
    modifier: Modifier = Modifier,
) {
    Row(
        modifier = modifier.fillMaxWidth(),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        QueueTabButton(QueueComponent.QueueTab.OUTGOING, outgoingCount, activeTab == QueueComponent.QueueTab.OUTGOING) {
            onSelect(QueueComponent.QueueTab.OUTGOING)
        }
        QueueTabButton(QueueComponent.QueueTab.INCOMING, incomingCount, activeTab == QueueComponent.QueueTab.INCOMING) {
            onSelect(QueueComponent.QueueTab.INCOMING)
        }
    }
}

@Composable
private fun RowScope.QueueTabButton(
    tab: QueueComponent.QueueTab,
    count: Int,
    isActive: Boolean,
    onClick: () -> Unit,
) {
    val tint = tab.tint()
    Row(
        modifier = Modifier
            .weight(1f)
            .clip(RoundedCornerShape(9.dp))
            .background(if (isActive) SurfaceHi else Color.Transparent)
            .border(1.dp, if (isActive) Border else Color.Transparent, RoundedCornerShape(9.dp))
            .clickable(onClick = onClick)
            .padding(horizontal = 10.dp, vertical = 8.dp),
        horizontalArrangement = Arrangement.spacedBy(7.dp, Alignment.CenterHorizontally),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        DirectionIcon(tab = tab, size = 14.dp, color = if (isActive) tint else TextMuted)
        Text(
            tab.label(),
            fontSize = 12.5.sp,
            fontWeight = FontWeight.W800,
            letterSpacing = (-0.125).sp,
            color = if (isActive) TextPrimary else TextSecondary,
        )
        Box(
            modifier = Modifier
                .defaultMinSize(minWidth = 20.dp)
                .clip(CircleShape)
                // ${tint}22 из макета — тот же tint на ~13% непрозрачности.
                .background(if (isActive) tint.copy(alpha = 0.133f) else SurfaceHi)
                .padding(horizontal = 6.dp, vertical = 2.dp),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                count.toString(),
                fontSize = 10.5.sp,
                fontWeight = FontWeight.W800,
                color = if (isActive) tint else TextSecondary,
            )
        }
    }
}

private fun QueueComponent.QueueTab.label(): String = when (this) {
    QueueComponent.QueueTab.OUTGOING -> "Исходящие"
    QueueComponent.QueueTab.INCOMING -> "Входящие"
}

private fun QueueComponent.QueueTab.tint(): Color = when (this) {
    QueueComponent.QueueTab.OUTGOING -> Accent
    QueueComponent.QueueTab.INCOMING -> Incoming
}

@Composable
private fun QueueItemRow(item: PendingSmsStatus, modifier: Modifier = Modifier, onClick: () -> Unit) {
    val (statusColor, statusLabel) = statusStyle(item.status)

    Column(modifier = modifier) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(onClick = onClick)
                .padding(vertical = 14.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    modifier = Modifier.padding(bottom = 4.dp),
                ) {
                    DirectionIcon(tab = QueueComponent.QueueTab.OUTGOING, size = 13.dp, color = Accent)
                    Text(
                        item.phone.ifEmpty { "—" },
                        fontSize = 14.sp,
                        fontWeight = FontWeight.W700,
                        fontFamily = FontFamily.Monospace,
                        color = TextPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false),
                    )
                    Text(
                        "#${item.smsId.take(8)}",
                        fontSize = 10.sp,
                        fontFamily = FontFamily.Monospace,
                        fontWeight = FontWeight.W600,
                        color = TextMuted,
                        letterSpacing = 0.02.sp,
                    )
                }

                Text(
                    item.text.ifEmpty { "отчёт о доставке" },
                    fontSize = 12.sp,
                    color = TextSecondary,
                    fontWeight = FontWeight.W500,
                    lineHeight = 17.4.sp,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(bottom = 10.dp),
                )

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    StatusBadge(color = statusColor, label = statusLabel)
                    Text(
                        formatAge(item.createdAt),
                        fontSize = 11.sp,
                        color = TextMuted,
                        fontWeight = FontWeight.W500,
                    )
                }
            }
            ChevronRightIcon(size = 16.dp, color = TextMuted)
        }
        HorizontalDivider(color = Border, thickness = 1.dp)
    }
}

/**
 * Строка входящей SMS — тот же макет, что и у исходящей (QueueItem с dir="in"),
 * но без чипа #id и возраста: у PendingIncomingSms нет ни id, ни времени получения.
 */
@Composable
private fun IncomingItemRow(item: PendingIncomingSms, modifier: Modifier = Modifier, onClick: () -> Unit) {
    Column(modifier = modifier) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .clickable(onClick = onClick)
                .padding(vertical = 14.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    modifier = Modifier.padding(bottom = 4.dp),
                ) {
                    DirectionIcon(tab = QueueComponent.QueueTab.INCOMING, size = 13.dp, color = Incoming)
                    Text(
                        item.correspondentPhoneNumber.ifEmpty { "—" },
                        fontSize = 14.sp,
                        fontWeight = FontWeight.W700,
                        fontFamily = FontFamily.Monospace,
                        color = TextPrimary,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                    )
                }

                Text(
                    item.message,
                    fontSize = 12.sp,
                    color = TextSecondary,
                    fontWeight = FontWeight.W500,
                    lineHeight = 17.4.sp,
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.padding(bottom = 10.dp),
                )

                StatusBadge(color = Warning, label = INCOMING_STATUS_LABEL)
            }
            ChevronRightIcon(size = 16.dp, color = TextMuted)
        }
        HorizontalDivider(color = Border, thickness = 1.dp)
    }
}

/** Единственное состояние входящей в очереди: получена, ждёт передачи на сервер. */
private const val INCOMING_STATUS_LABEL = "Получено"

@Composable
private fun StatusBadge(color: Color, label: String) {
    Row(
        modifier = Modifier
            .clip(CircleShape)
            .background(color.copy(alpha = 0.1f))
            .padding(start = 8.dp, end = 10.dp, top = 4.dp, bottom = 4.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        Box(modifier = Modifier.size(5.dp).clip(CircleShape).background(color))
        Text(
            label.uppercase(),
            fontSize = 10.sp,
            fontWeight = FontWeight.W800,
            letterSpacing = 0.05.sp,
            color = color,
        )
    }
}

@Composable
private fun IncomingDetail(item: PendingIncomingSms, onClose: () -> Unit) {
    Dialog(
        onDismissRequest = onClose,
        properties = DialogProperties(usePlatformDefaultWidth = false),
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = 0.72f))
                .clickable(onClick = onClose),
            contentAlignment = Alignment.Center,
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth(0.9f)
                    .clip(RoundedCornerShape(18.dp))
                    .background(Surface)
                    .border(1.dp, Border, RoundedCornerShape(18.dp))
                    .clickable(onClick = {}),
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 18.dp, vertical = 15.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        DirectionIcon(tab = QueueComponent.QueueTab.INCOMING, size = 15.dp, color = Incoming)
                        Text(
                            "Входящее SMS",
                            fontSize = 15.sp,
                            fontWeight = FontWeight.W800,
                            color = TextPrimary,
                            letterSpacing = (-0.15).sp,
                        )
                    }
                    Box(
                        modifier = Modifier
                            .size(30.dp)
                            .clip(CircleShape)
                            .background(SurfaceHi)
                            .border(1.dp, Border, CircleShape)
                            .clickable(onClick = onClose),
                        contentAlignment = Alignment.Center,
                    ) {
                        CloseIcon(size = 13.dp, color = TextSecondary)
                    }
                }
                HorizontalDivider(color = Border, thickness = 1.dp)

                Column(
                    modifier = Modifier.padding(18.dp),
                    verticalArrangement = Arrangement.spacedBy(16.dp),
                ) {
                    DetailSection("Статус") {
                        StatusBadge(color = Warning, label = INCOMING_STATUS_LABEL)
                    }
                    DetailSection("Отправитель") {
                        Text(
                            item.correspondentPhoneNumber.ifEmpty { "—" },
                            fontSize = 15.sp,
                            fontWeight = FontWeight.W700,
                            color = TextPrimary,
                            fontFamily = FontFamily.Monospace,
                        )
                    }
                    DetailSection("Сообщение") {
                        Text(
                            item.message,
                            fontSize = 13.sp,
                            color = TextPrimary,
                            fontWeight = FontWeight.W500,
                            lineHeight = 19.5.sp,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(Background)
                                .border(1.dp, Border, RoundedCornerShape(10.dp))
                                .padding(horizontal = 13.dp, vertical = 11.dp),
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun QueueDetail(item: PendingSmsStatus, onClose: () -> Unit) {
    val (statusColor, statusLabel) = statusStyle(item.status)
    Dialog(
        onDismissRequest = onClose,
        properties = DialogProperties(usePlatformDefaultWidth = false),
    ) {
        Box(
            modifier = Modifier
                .fillMaxSize()
                .background(Color.Black.copy(alpha = 0.72f))
                .clickable(onClick = onClose),
            contentAlignment = Alignment.Center,
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth(0.9f)
                    .clip(RoundedCornerShape(18.dp))
                    .background(Surface)
                    .border(1.dp, Border, RoundedCornerShape(18.dp))
                    .clickable(onClick = {})  // consume clicks
            ) {
                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 18.dp, vertical = 15.dp),
                    horizontalArrangement = Arrangement.SpaceBetween,
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        DirectionIcon(tab = QueueComponent.QueueTab.OUTGOING, size = 15.dp, color = Accent)
                        Text(
                            "Исходящее SMS",
                            fontSize = 15.sp,
                            fontWeight = FontWeight.W800,
                            color = TextPrimary,
                            letterSpacing = (-0.15).sp,
                        )
                    }
                    Box(
                        modifier = Modifier
                            .size(30.dp)
                            .clip(CircleShape)
                            .background(SurfaceHi)
                            .border(1.dp, Border, CircleShape)
                            .clickable(onClick = onClose),
                        contentAlignment = Alignment.Center,
                    ) {
                        CloseIcon(size = 13.dp, color = TextSecondary)
                    }
                }
                HorizontalDivider(color = Border, thickness = 1.dp)

                Column(
                    modifier = Modifier.padding(18.dp),
                    verticalArrangement = Arrangement.spacedBy(16.dp),
                ) {
                    DetailSection("Статус") {
                        Row(
                            modifier = Modifier
                                .clip(CircleShape)
                                .background(statusColor.copy(alpha = 0.1f))
                                .padding(horizontal = 11.dp, vertical = 5.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(6.dp),
                        ) {
                            Box(Modifier.size(6.dp).clip(CircleShape).background(statusColor))
                            Text(statusLabel.uppercase(), fontSize = 11.sp, fontWeight = FontWeight.W800, letterSpacing = 0.05.sp, color = statusColor)
                        }
                    }
                    DetailSection("Получатель") {
                        Text(item.phone.ifEmpty { "—" }, fontSize = 15.sp, fontWeight = FontWeight.W700, color = TextPrimary, fontFamily = FontFamily.Monospace)
                    }
                    DetailSection("Сообщение") {
                        Text(
                            item.text.ifEmpty { "отчёт о доставке" },
                            fontSize = 13.sp,
                            color = TextPrimary,
                            fontWeight = FontWeight.W500,
                            lineHeight = 19.5.sp,
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(Background)
                                .border(1.dp, Border, RoundedCornerShape(10.dp))
                                .padding(horizontal = 13.dp, vertical = 11.dp),
                        )
                    }
                    DetailSection("ID сообщения") {
                        Text(item.smsId, fontSize = 12.sp, fontWeight = FontWeight.W600, color = TextPrimary, fontFamily = FontFamily.Monospace)
                    }

                    if (item.status.isError && item.error != null) {
                        Column(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(10.dp))
                                .background(Error.copy(alpha = 0.07f))
                                .border(1.dp, Error.copy(alpha = 0.18f), RoundedCornerShape(10.dp))
                                .padding(horizontal = 13.dp, vertical = 12.dp),
                            verticalArrangement = Arrangement.spacedBy(7.dp),
                        ) {
                            Text(
                                "ТЕКСТ ОШИБКИ",
                                fontSize = 10.sp,
                                fontWeight = FontWeight.W800,
                                letterSpacing = 0.06.sp,
                                color = Error,
                            )
                            Text(item.error, fontSize = 13.sp, color = TextPrimary, fontWeight = FontWeight.W500, lineHeight = 19.5.sp)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun DetailSection(label: String, content: @Composable () -> Unit) {
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Text(
            label.uppercase(),
            fontSize = 10.sp,
            fontWeight = FontWeight.W700,
            letterSpacing = 0.07.sp,
            color = TextMuted,
        )
        content()
    }
}

private fun SmsStatus.label(): String = when (this) {
    SmsStatus.PROCESSING     -> "В ожидании"
    SmsStatus.SENT           -> "Отправлено"
    SmsStatus.DELIVERED      -> "Доставлено"
    SmsStatus.SEND_ERROR     -> "Ошибка отправки"
    SmsStatus.DELIVERY_ERROR -> "Ошибка доставки"
}

private fun statusStyle(status: SmsStatus): Pair<Color, String> = Pair(
    when (status) {
        SmsStatus.PROCESSING     -> Color(0xFFF59E0B)
        SmsStatus.SENT           -> Color(0xFF666666)
        SmsStatus.DELIVERED      -> Color(0xFF3ECF6A)
        SmsStatus.SEND_ERROR,
        SmsStatus.DELIVERY_ERROR -> Color(0xFFE84040)
    },
    status.label(),
)

private fun formatAge(createdAt: Long): String {
    val diff = System.currentTimeMillis() - createdAt
    val minutes = diff / 60_000
    return when {
        minutes < 1  -> "только что"
        minutes < 60 -> "$minutes мин"
        else         -> SimpleDateFormat("HH:mm", Locale.getDefault()).format(Date(createdAt))
    }
}

// Canvas icons for QueueScreen
@Composable
private fun CloseIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        val path = Path().apply {
            moveTo(6f * s, 6f * s); lineTo(18f * s, 18f * s)
            moveTo(18f * s, 6f * s); lineTo(6f * s, 18f * s)
        }
        drawPath(path, color = color, style = Stroke(
            width = 2.5f * s,
            cap = StrokeCap.Round,
        )
        )
    }
}

/** Стрелка направления из макета: вверх — исходящие, вниз — входящие. */
@Composable
private fun DirectionIcon(tab: QueueComponent.QueueTab, size: Dp, color: Color) {
    when (tab) {
        QueueComponent.QueueTab.OUTGOING -> OutgoingIcon(size, color)
        QueueComponent.QueueTab.INCOMING -> IncomingIcon(size, color)
    }
}

@Composable
internal fun OutgoingIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        val path = Path().apply {
            moveTo(12f * s, 20f * s); lineTo(12f * s, 5f * s)
            moveTo(6f * s, 11f * s); lineTo(12f * s, 5f * s); lineTo(18f * s, 11f * s)
        }
        drawPath(path, color = color, style = Stroke(
            width = 2.6f * s,
            cap = StrokeCap.Round,
            join = StrokeJoin.Round,
        )
        )
    }
}

@Composable
internal fun IncomingIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        val path = Path().apply {
            moveTo(12f * s, 4f * s); lineTo(12f * s, 19f * s)
            moveTo(18f * s, 13f * s); lineTo(12f * s, 19f * s); lineTo(6f * s, 13f * s)
        }
        drawPath(path, color = color, style = Stroke(
            width = 2.6f * s,
            cap = StrokeCap.Round,
            join = StrokeJoin.Round,
        )
        )
    }
}

@Composable
private fun ChevronRightIcon(size: Dp, color: Color) {
    Canvas(modifier = Modifier.size(size)) {
        val s = size.toPx() / 24f
        val path = Path().apply {
            moveTo(9f * s, 18f * s); lineTo(15f * s, 12f * s); lineTo(9f * s, 6f * s)
        }
        drawPath(path, color = color, style = Stroke(
            width = 2f * s,
            cap = StrokeCap.Round,
            join = StrokeJoin.Round,
        )
        )
    }
}
