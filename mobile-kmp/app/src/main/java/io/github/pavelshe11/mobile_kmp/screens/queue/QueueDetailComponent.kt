package io.github.pavelshe11.mobile_kmp.screens.queue

import com.arkivanov.decompose.ComponentContext
import io.github.pavelshe11.mobile_kmp.data.PendingSmsStatus

class QueueDetailComponent(
    componentContext: ComponentContext,
    val item: PendingSmsStatus,
    val onClose: () -> Unit,
) : ComponentContext by componentContext
