package io.github.pavelshe11.smsagent.service

import io.github.pavelshe11.smsagent.data.GatewaySnapshot
import io.github.pavelshe11.smsagent.store.UnbindPhase
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class GatewayServiceLifetimeTest {
    @Test
    fun `manual detach holds the service until the last queue and worker finish`() = runTest {
        val input = MutableStateFlow(GatewayLifetimeInput(GatewaySnapshot("old", true)))
        var files = setOf("old")
        val decisions = mutableListOf<Boolean>()
        backgroundScope.launch {
            gatewayLifetimeDecisions(input) { files }.map { it.keepRunning }.toList(decisions)
        }
        runCurrent()
        assertTrue(decisions.last())

        input.value = GatewayLifetimeInput(GatewaySnapshot("old", false), UnbindPhase.IN_PROGRESS)
        runCurrent()
        assertTrue(decisions.last())
        input.value = input.value.copy(unbindPhase = UnbindPhase.DONE)
        runCurrent()
        assertTrue(decisions.last())

        input.value = GatewayLifetimeInput(GatewaySnapshot(null, false))
        runCurrent()
        assertTrue(decisions.last())
        input.value = input.value.copy(drainingSessionsCount = 1)
        files = emptySet()
        runCurrent()
        assertTrue(decisions.last())

        input.value = input.value.copy(drainingSessionsCount = 0)
        runCurrent()
        assertFalse(decisions.last())
    }

    @Test
    fun `a disconnected active account does not hold the service with its own queue`() = runTest {
        val input = MutableStateFlow(GatewayLifetimeInput(GatewaySnapshot("current", true)))
        val decisions = mutableListOf<Boolean>()
        backgroundScope.launch {
            gatewayLifetimeDecisions(input) { setOf("current") }.map { it.keepRunning }.toList(decisions)
        }
        runCurrent()
        input.value = GatewayLifetimeInput(GatewaySnapshot("current", false))
        runCurrent()
        assertEquals(listOf(true, false), decisions)
    }

    @Test
    fun `a cold service waits for the disk scan before stopping`() = runTest {
        val files = CompletableDeferred<Set<String>>()
        val decisions = mutableListOf<Boolean>()
        val input = MutableStateFlow(GatewayLifetimeInput(GatewaySnapshot(null, false)))
        backgroundScope.launch {
            gatewayLifetimeDecisions(input) { files.await() }.map { it.keepRunning }.toList(decisions)
        }
        runCurrent()
        assertTrue(decisions.isEmpty())
        files.complete(emptySet())
        runCurrent()
        assertEquals(listOf(false), decisions)
    }

    @Test
    fun `a new connection invalidates a delayed decision to stop`() = runTest {
        val files = CompletableDeferred<Set<String>>()
        val decisions = mutableListOf<Boolean>()
        val input = MutableStateFlow(GatewayLifetimeInput(GatewaySnapshot("current", false)))
        backgroundScope.launch {
            gatewayLifetimeDecisions(input) { files.await() }.map { it.keepRunning }.toList(decisions)
        }
        runCurrent()

        input.value = GatewayLifetimeInput(GatewaySnapshot("current", true))
        runCurrent()
        files.complete(emptySet())
        runCurrent()
        assertEquals(listOf(true), decisions)
    }
}
