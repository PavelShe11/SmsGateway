package io.github.pavelshe11.smsagent.service

import io.github.pavelshe11.smsagent.data.GatewaySnapshot
import io.github.pavelshe11.smsagent.di.AppGraph
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withContext

internal fun shouldStartGatewayService(
    snapshot: GatewaySnapshot,
    canConnect: Boolean,
    queueAccountIds: Set<String>,
): Boolean = (snapshot.connectionRequested && snapshot.activeUserId != null && canConnect) ||
    orphanedQueueAccountIds(queueAccountIds, snapshot.activeUserId).isNotEmpty()

internal suspend fun AppGraph.hasGatewayWork(snapshot: GatewaySnapshot): Boolean {
    val canConnect = snapshot.connectionRequested && snapshot.activeUserId != null &&
        smsPermissionChecker.isSmsGranted() && storage.riskAccepted.first()
    if (snapshot.connectionRequested && !canConnect) storage.clearConnectionRequest(snapshot)
    val queueAccountIds = withContext(Dispatchers.IO) { accountRepository.accountIds }
    return shouldStartGatewayService(snapshot, canConnect, queueAccountIds)
}
