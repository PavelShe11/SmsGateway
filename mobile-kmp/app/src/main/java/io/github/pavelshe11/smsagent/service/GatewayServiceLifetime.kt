package io.github.pavelshe11.smsagent.service

import io.github.pavelshe11.smsagent.data.GatewaySnapshot
import io.github.pavelshe11.smsagent.store.UnbindPhase
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.mapLatest

internal data class GatewayLifetimeInput(
    val snapshot: GatewaySnapshot,
    val unbindPhase: UnbindPhase = UnbindPhase.NONE,
    val drainingSessionsCount: Int = 0,
)

internal data class GatewayLifetimeDecision(
    val input: GatewayLifetimeInput,
    val keepRunning: Boolean,
    val orphanedQueueCount: Int,
)

internal fun orphanedQueueAccountIds(accountIds: Set<String>, activeUserId: String?): Set<String> =
    if (activeUserId == null) accountIds else accountIds - activeUserId

@OptIn(ExperimentalCoroutinesApi::class)
internal fun gatewayLifetimeDecisions(
    input: Flow<GatewayLifetimeInput>,
    readQueueAccountIds: suspend () -> Set<String>,
): Flow<GatewayLifetimeDecision> = input.mapLatest { state ->
    val orphanedQueueCount = orphanedQueueAccountIds(readQueueAccountIds(), state.snapshot.activeUserId).size
    val keepRunning = state.snapshot.connectionRequested ||
        state.unbindPhase == UnbindPhase.IN_PROGRESS ||
        state.unbindPhase == UnbindPhase.DONE ||
        state.drainingSessionsCount > 0 ||
        orphanedQueueCount > 0
    GatewayLifetimeDecision(state, keepRunning, orphanedQueueCount)
}
