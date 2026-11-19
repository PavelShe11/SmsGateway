package io.github.pavelshe11.smsagent.service

import io.github.pavelshe11.smsagent.data.GatewaySnapshot
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class GatewayDrainRecoveryTest {
    @Test
    fun startsForDetachedQueueWithoutConnectionRequest() {
        val snapshot = GatewaySnapshot(activeUserId = null, connectionRequested = false)

        assertTrue(shouldStartGatewayService(snapshot, false, setOf("detached")))
        assertFalse(shouldStartGatewayService(snapshot, false, emptySet()))
    }

    @Test
    fun ignoresActiveAccountQueueWhenDisconnected() {
        val snapshot = GatewaySnapshot(activeUserId = "active", connectionRequested = false)

        assertFalse(shouldStartGatewayService(snapshot, true, setOf("active")))
        assertTrue(shouldStartGatewayService(snapshot, true, setOf("active", "detached")))
    }

    @Test
    fun permissionGateOnlyAppliesToConnecting() {
        val snapshot = GatewaySnapshot(activeUserId = "active", connectionRequested = true)

        assertTrue(shouldStartGatewayService(snapshot, true, emptySet()))
        assertFalse(shouldStartGatewayService(snapshot, false, setOf("active")))
        assertTrue(shouldStartGatewayService(snapshot, false, setOf("active", "detached")))
        assertFalse(shouldStartGatewayService(snapshot.copy(activeUserId = null), true, emptySet()))
    }
}
