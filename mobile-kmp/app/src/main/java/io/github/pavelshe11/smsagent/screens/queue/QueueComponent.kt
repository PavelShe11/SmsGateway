package io.github.pavelshe11.smsagent.screens.queue

import com.arkivanov.decompose.ComponentContext
import com.arkivanov.decompose.router.slot.ChildSlot
import com.arkivanov.decompose.router.slot.SlotNavigation
import com.arkivanov.decompose.router.slot.activate
import com.arkivanov.decompose.router.slot.childSlot
import com.arkivanov.decompose.router.slot.dismiss
import com.arkivanov.decompose.value.Value
import com.arkivanov.essenty.lifecycle.coroutines.coroutineScope
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import dev.zacsweers.metro.Assisted
import dev.zacsweers.metro.AssistedFactory
import dev.zacsweers.metro.AssistedInject
import io.github.pavelshe11.smsagent.data.PendingIncomingSms
import io.github.pavelshe11.smsagent.data.PendingSmsStatus
import io.github.pavelshe11.smsagent.repository.SmsRepository
import io.github.pavelshe11.smsagent.store.GatewayStore
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn

@AssistedInject
class QueueComponent(
    @Assisted componentContext: ComponentContext,
    @Assisted val onClose: () -> Unit,
    /** Стартовая вкладка: с какой плитки на главной пришли. Дальше вкладку ведёт пейджер. */
    @Assisted val initialTab: QueueTab,
    gatewayStore: GatewayStore,
    private val smsRepository: SmsRepository,
) : ComponentContext by componentContext {

    @AssistedFactory
    fun interface Factory {
        fun create(
            componentContext: ComponentContext,
            onClose: () -> Unit,
            initialTab: QueueTab,
        ): QueueComponent
    }

    /** Направление очереди. Порядок констант = порядок страниц в HorizontalPager. */
    enum class QueueTab { OUTGOING, INCOMING }

    private val scope = coroutineScope(Dispatchers.Main + SupervisorJob())

    val outgoingQueue: StateFlow<List<PendingSmsStatus>> =
        gatewayStore.stateFlow(scope)
            .map { it.outgoingQueue }
            .stateIn(scope, SharingStarted.Eagerly, emptyList())

    val incomingQueue: StateFlow<List<PendingIncomingSms>> =
        gatewayStore.stateFlow(scope)
            .map { it.incomingQueue }
            .stateIn(scope, SharingStarted.Eagerly, emptyList())

    val isConnected: StateFlow<Boolean> =
        gatewayStore.stateFlow(scope)
            .map { it.isConnected }
            .stateIn(scope, SharingStarted.Eagerly, false)

    // Текущей вкладки здесь нет намеренно: её ведёт rememberPagerState в QueueSheet.
    // Дублировать её во втором держателе значит ловить рассинхрон на каждом свайпе.

    private data class DetailConfig(val item: PendingSmsStatus)

    private val detailNav = SlotNavigation<DetailConfig>()

    val detailSheet: Value<ChildSlot<*, QueueDetailComponent>> = childSlot(
        source = detailNav,
        serializer = null,
        handleBackButton = true,
    ) { config, ctx ->
        QueueDetailComponent(
            componentContext = ctx,
            item = config.item,
            onClose = detailNav::dismiss,
        )
    }

    fun showDetail(item: PendingSmsStatus) = detailNav.activate(DetailConfig(item))

    suspend fun clearQueue(tab: QueueTab) {
        smsRepository.clearActiveQueue(outgoing = tab == QueueTab.OUTGOING)
    }

    fun dismissSheets() = detailNav.dismiss()
}
