package io.github.pavelshe11.mobile_kmp.screens.queue

import com.arkivanov.decompose.ComponentContext
import io.github.pavelshe11.mobile_kmp.data.SmsActivityItem

class QueueDetailComponent(
    componentContext: ComponentContext,
    val item: SmsActivityItem,
    val onClose: () -> Unit,
) : ComponentContext by componentContext
