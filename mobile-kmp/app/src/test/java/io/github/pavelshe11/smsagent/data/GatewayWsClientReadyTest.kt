package io.github.pavelshe11.smsagent.data

import io.ktor.client.HttpClient
import io.ktor.client.plugins.websocket.DefaultClientWebSocketSession
import io.ktor.websocket.readText
import io.ktor.websocket.Frame
import io.mockk.*
import kotlinx.coroutines.*
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.test.*
import org.junit.Assert.*
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class GatewayWsClientReadyTest {
    private val handler = mockk<GatewayWsHandler>()
    private val info = mockk<DeviceInfo>(relaxed = true)
    private val sent = mutableListOf<String>()
    private val frames = Channel<Frame>(Channel.UNLIMITED)
    private val session = mockk<DefaultClientWebSocketSession>()

    init {
        every { handler.buildRouter(any()) } returns WsRouter()
        every { session.incoming } returns frames
        every { session.coroutineContext } returns SupervisorJob()
        coEvery { session.send(any()) } coAnswers { sent += (firstArg<Frame>() as Frame.Text).readText() }
    }

    private fun client() = GatewayWsClient(mockk<HttpClient>(), handler, info)

    @Test fun `heartbeat continues but ready waits for confirmed synchronization`() = runTest {
        val confirmed = CompletableDeferred<Unit>()
        val job = backgroundScope.launch { client().runSession(session, userId = "A", synchronizeBeforeReady = { confirmed.await() }) }
        runCurrent()
        assertTrue(sent.any { it.contains("device:heartbeat") })
        assertFalse(sent.any { it.contains("device:ready") })
        confirmed.complete(Unit)
        runCurrent()
        assertEquals(1, sent.count { it.contains("device:ready") })
        assertTrue(sent.single { it.contains("device:ready") }.contains("\"data\":{}"))
        job.cancelAndJoin()
    }

    @Test fun `cancelled old synchronization cannot send ready into another session`() = runTest {
        val lateResponse = CompletableDeferred<Unit>()
        val client = client()
        val old = backgroundScope.launch { client.runSession(session, userId = "A", synchronizeBeforeReady = { withContext(NonCancellable) { lateResponse.await() } }) }
        runCurrent()
        old.cancel()
        lateResponse.complete(Unit)
        old.join()
        runCurrent()
        assertFalse(sent.any { it.contains("device:ready") })
    }

    @Test fun `account change suppresses ready after successful sync`() = runTest {
        val job = backgroundScope.launch {
            client().runSession(session, userId = "A", synchronizeBeforeReady = {}, isCurrentAccount = { false })
        }
        runCurrent()
        job.join()
        assertFalse(sent.any { it.contains("device:ready") })
    }

    @Test fun `failed synchronization never sends ready`() = runTest {
        val job = backgroundScope.launch { client().runSession(session, userId = "A", synchronizeBeforeReady = { throw UnauthorizedException() }) }
        runCurrent()
        job.join()
        assertFalse(sent.any { it.contains("device:ready") })
    }
}
