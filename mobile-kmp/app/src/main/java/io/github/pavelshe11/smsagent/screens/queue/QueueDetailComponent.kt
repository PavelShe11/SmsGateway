package io.github.pavelshe11.smsagent.screens.queue

import com.arkivanov.decompose.ComponentContext
import io.github.pavelshe11.smsagent.data.PendingSmsStatus

class QueueDetailComponent(
    componentContext: ComponentContext,
    val item: PendingSmsStatus,
    val onClose: () -> Unit,
) : ComponentContext by componentContext
