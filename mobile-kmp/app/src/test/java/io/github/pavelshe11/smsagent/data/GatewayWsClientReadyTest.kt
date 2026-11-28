package io.github.pavelshe11.smsagent.data

import io.ktor.client.HttpClient
import io.ktor.client.plugins.websocket.DefaultClientWebSocketSession
import io.ktor.websocket.readText
import io.ktor.websocket.Frame
import io.mockk.*
import kotlinx.coroutines.*
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.test.*
import kotlinx.serialization.json.*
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

    private fun events(name: String) = sent.map { Json.parseToJsonElement(it).jsonObject }
        .filter { it.getValue("event").jsonPrimitive.content == name }

    @Test fun `heartbeat continues but ready waits for confirmed synchronization`() = runTest {
        val confirmed = CompletableDeferred<Unit>()
        val job = backgroundScope.launch { client().runSession(session, userId = "A", synchronizeBeforeReady = { confirmed.await() }) }
        runCurrent()
        assertTrue(events("device:heartbeat").isNotEmpty())
        assertTrue(events("device:ready").isEmpty())
        confirmed.complete(Unit)
        runCurrent()
        assertEquals(buildJsonObject {}, events("device:ready").single().getValue("data"))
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
        assertTrue(events("device:ready").isEmpty())
    }

    @Test fun `account change suppresses ready after successful sync`() = runTest {
        val job = backgroundScope.launch {
            client().runSession(session, userId = "A", synchronizeBeforeReady = {}, isCurrentAccount = { false })
        }
        runCurrent()
        job.join()
        assertTrue(events("device:ready").isEmpty())
    }

    @Test fun `failed synchronization never sends ready`() = runTest {
        val job = backgroundScope.launch { client().runSession(session, userId = "A", synchronizeBeforeReady = { throw UnauthorizedException() }) }
        runCurrent()
        job.join()
        assertTrue(events("device:ready").isEmpty())
    }
}
