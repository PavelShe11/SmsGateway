package io.github.pavelshe11.smsagent.repository

import android.content.Context
import io.github.pavelshe11.smsagent.data.*
import io.mockk.*
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

@OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
class SmsQueueClearTest {
    @get:Rule val files = TemporaryFolder()
    private val context by lazy { mockk<Context> { every { filesDir } returns files.root } }
    private val settings by lazy { AccountSettingsStorage(context) }
    private val queues by lazy { SmsQueueStorage(context) }
    private val api = mockk<GatewayApiClient>()
    private val activeUser = MutableStateFlow<String?>("user")
    private val app = mockk<AppStorage> { every { activeUserId } returns activeUser }
    private val accounts by lazy { AccountRepository(settings, api, queues, app) }
    private val repo by lazy { SmsRepository(queues, settings, api, app, accounts) }

    private suspend fun seed(user: String) {
        accounts.updateForAccount(user) { AccountSettings(deviceToken = "token", serverUrl = "http://server/api") }
        queues.forAccount(user).add("out", "123", "outgoing")
        queues.forAccount(user).addIncoming(PendingIncomingSms("456", "incoming"))
    }

    private suspend fun close() {
        for (user in listOf("user", "other")) {
            queues.forget(user)
            settings.forget(user)
        }
    }

    @Test fun `clear removes only selected direction of active account and persists`() = runTest {
        try {
            seed("user")
            seed("other")
            repo.clearActiveQueue(outgoing = false)
            val queue = queues.forAccount("user")
            assertTrue(queue.incoming.first().isEmpty())
            assertEquals(1, queue.outgoing.first().size)
            assertEquals(1, queues.forAccount("other").incoming.first().size)
            queue.addIncoming(PendingIncomingSms("new", "keep"))
            repo.clearActiveQueue(outgoing = true)
            assertTrue(queue.outgoing.first().isEmpty())
            assertEquals("keep", queue.incoming.first().single().message)
            assertEquals(1, queues.forAccount("other").outgoing.first().size)
            queue.close()
            val reopened = SmsQueue.open(queues.file("user"))
            try {
                assertTrue(reopened.outgoing.first().isEmpty())
                assertEquals("keep", reopened.incoming.first().single().message)
            } finally { reopened.close() }
        } finally { close() }
    }

    @Test fun `clear waits for sync so an old response cannot drop new incoming`() = runTest {
        try {
            seed("user")
            val entered = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            coEvery { api.sendSmsAll(any(), any(), any()) } coAnswers {
                entered.complete(Unit)
                release.await()
                Result.success(Unit)
            }
            val sync = async { repo.syncAll("user") }
            entered.await()
            val clear = async { repo.clearActiveQueue(outgoing = false) }
            runCurrent()
            assertFalse(clear.isCompleted)
            release.complete(Unit)
            assertTrue(sync.await().isSuccess)
            clear.await()
            queues.forAccount("user").addIncoming(PendingIncomingSms("new", "keep"))
            assertEquals("keep", queues.forAccount("user").incoming.first().single().message)
        } finally { close() }
    }

    @Test fun `no active account does not create queue files`() = runTest {
        activeUser.value = null
        repo.clearActiveQueue(outgoing = true)
        repo.clearActiveQueue(outgoing = false)
        assertTrue(queues.accountIds.isEmpty())
    }

    @Test fun `forgotten active account is not recreated by clear`() = runTest {
        repo.clearActiveQueue(outgoing = true)
        assertTrue(queues.accountIds.isEmpty())
        assertFalse(settings.exists("user"))
    }
}
