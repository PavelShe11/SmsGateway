package io.github.pavelshe11.smsagent.data

import android.content.Context
import android.content.Intent
import io.github.pavelshe11.smsagent.repository.AccountRepository
import io.github.pavelshe11.smsagent.repository.SmsRepository
import io.mockk.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runTest
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.IOException

class SmsSenderTest {
    @get:Rule val files = TemporaryFolder()
    private val task = SendSmsTask("sms", "body", "123", 0)

    private inner class Fixture {
        val context = mockk<Context> { every { filesDir } returns files.root }
        val settings = AccountSettingsStorage(context)
        val queues = SmsQueueStorage(context)
        val api = mockk<GatewayApiClient>()
        val app = mockk<AppStorage> { every { activeUserId } returns MutableStateFlow<String?>("user") }
        val accounts = AccountRepository(settings, api, queues, app)
        val repo = SmsRepository(queues, settings, api, app, accounts)
        val sender = SmsSender(context, repo)
        val reports = mutableListOf<PendingSmsStatus>()

        suspend fun open() {
            accounts.updateForAccount("user") { AccountSettings(deviceToken = "token", serverUrl = "http://server/api") }
            coEvery { api.updateSmsStatuses(any(), any(), any()) } coAnswers {
                val batch = firstArg<List<PendingSmsStatus>>()
                reports += batch
                Result.success(batch.mapTo(mutableSetOf()) { it.smsId })
            }
        }

        suspend fun close() {
            queues.forget("user")
            settings.forget("user")
        }
    }

    @Test fun `flush waits for Android submission and preserves local timestamp`() = runTest {
        val f = Fixture()
        f.open()
        try {
            val entered = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            val send = async { f.sender.sendTask(task, "user") { entered.complete(Unit); release.await() } }
            entered.await()
            val queued = f.queues.forAccount("user").outgoing.first().single()
            assertTrue(queued.submissionPending)
            assertTrue(f.repo.flush("user").isSuccess)
            assertTrue(f.reports.isEmpty())
            release.complete(Unit)
            send.await()
            assertTrue(f.repo.flush("user").isSuccess)
            assertEquals(SmsStatus.ON_DEVICE, f.reports.single().status)
            assertEquals(queued.statusAt, f.reports.single().statusAt)
        } finally { f.close() }
    }

    @Test fun `synchronous Android rejection reports only send error`() = runTest {
        val f = Fixture()
        f.open()
        try {
            f.sender.sendTask(task, "user") {
                assertTrue(f.repo.flush("user").isSuccess)
                throw SecurityException("permission revoked")
            }
            assertTrue(f.repo.flush("user").isSuccess)
            assertEquals(listOf(SmsStatus.SEND_ERROR), f.reports.map { it.status })
            assertFalse(f.reports.single().submissionPending)
        } finally { f.close() }
    }

    @Test fun `callback intent preparation failure also persists send error`() = runTest {
        val f = Fixture()
        f.open()
        mockkConstructor(Intent::class)
        try {
            every { anyConstructed<Intent>().setAction(any()) } throws SecurityException("intent denied")
            f.sender.sendTask(task, "user")
            assertTrue(f.repo.flush("user").isSuccess)
            assertEquals(listOf(SmsStatus.SEND_ERROR), f.reports.map { it.status })
            assertEquals("intent denied", f.reports.single().error)
        } finally {
            unmockkConstructor(Intent::class)
            f.close()
        }
    }

    @Test fun `slot lookup failure does not hide Android rejection`() = runTest {
        val f = Fixture()
        f.open()
        mockkObject(SmsBroadcastContract)
        try {
            every { SmsBroadcastContract.resolveActualSlot(any(), any()) } throws IllegalStateException("telephony unavailable")
            f.sender.sendTask(task, "user") { throw SecurityException("permission revoked") }
            assertTrue(f.repo.flush("user").isSuccess)
            assertEquals(listOf(SmsStatus.SEND_ERROR), f.reports.map { it.status })
            assertEquals("permission revoked", f.reports.single().error)
            assertNull(f.reports.single().simSlot)
            assertFalse(f.reports.single().submissionPending)
        } finally {
            unmockkObject(SmsBroadcastContract)
            f.close()
        }
    }

    @Test fun `slot lookup cancellation propagates without reporting send error`() = runTest {
        val f = Fixture()
        f.open()
        mockkObject(SmsBroadcastContract)
        try {
            every { SmsBroadcastContract.resolveActualSlot(any(), any()) } throws CancellationException("stopped")
            try {
                f.sender.sendTask(task, "user") { throw SecurityException("permission revoked") }
                fail("cancellation swallowed")
            } catch (_: CancellationException) { }
            assertTrue(f.queues.forAccount("user").outgoing.first().single().submissionPending)
            assertTrue(f.repo.flush("user").isSuccess)
            assertTrue(f.reports.isEmpty())
        } finally {
            unmockkObject(SmsBroadcastContract)
            f.close()
        }
    }

    @Test fun `account removed during submission is not recreated by completion`() = runTest {
        val f = Fixture()
        f.open()
        try {
            f.sender.sendTask(task, "user") {
                f.queues.forget("user")
                f.settings.forget("user")
            }
            assertFalse(f.settings.exists("user"))
            assertTrue(f.queues.accountIds.isEmpty())
        } finally { f.close() }
    }

    @Test fun `early callback can synchronize before submission returns without recreation`() = runTest {
        for (status in listOf(SmsStatus.SENT, SmsStatus.DELIVERED)) {
            val f = Fixture()
            f.open()
            try {
                f.sender.sendTask(task, "user") {
                    f.repo.updateStatus("user", task.smsId, status, statusAt = 42L)
                    assertTrue(f.repo.flush("user").isSuccess)
                    assertTrue(f.queues.forAccount("user").outgoing.first().isEmpty())
                }
                assertEquals(listOf(status), f.reports.map { it.status })
                assertTrue(f.queues.forAccount("user").outgoing.first().isEmpty())
            } finally { f.close() }
        }
    }

    @Test fun `early callback keeps newer status after submission returns`() = runTest {
        val f = Fixture()
        f.open()
        try {
            f.sender.sendTask(task, "user") { f.repo.updateStatus("user", task.smsId, SmsStatus.DELIVERED, statusAt = 42L) }
            val result = f.queues.forAccount("user").outgoing.first().single()
            assertEquals(SmsStatus.DELIVERED, result.status)
            assertEquals(42L, result.statusAt)
            assertTrue(result.readyToSync)
        } finally { f.close() }
    }

    @Test fun `duplicate while Android is submitting neither resends nor opens gate`() = runTest {
        val f = Fixture()
        f.open()
        try {
            var submissions = 0
            f.sender.sendTask(task, "user") {
                submissions++
                f.sender.sendTask(task, "user") { submissions++ }
                assertTrue(f.queues.forAccount("user").outgoing.first().single().submissionPending)
                assertTrue(f.repo.flush("user").isSuccess)
                assertTrue(f.reports.isEmpty())
            }
            assertEquals(1, submissions)
        } finally { f.close() }
    }

    @Test fun `disk failure after Android accepts does not report send error or retry`() = runTest {
        val repo = mockk<SmsRepository>()
        coEvery { repo.enqueue(any(), any(), any(), any(), any()) } returnsMany listOf(true, false)
        coEvery { repo.markSubmitted("user", task.smsId) } throws IOException("disk failed")
        val sender = SmsSender(mockk(), repo)
        var submissions = 0
        sender.sendTask(task, "user") { submissions++ }
        sender.sendTask(task, "user") { submissions++ }
        assertEquals(1, submissions)
        coVerify(exactly = 0) { repo.updateStatus(any(), any(), any(), any(), any(), any(), any()) }
    }

    @Test fun `cancellation leaves unknown submission blocked after restart and duplicate`() = runTest {
        val f = Fixture()
        f.open()
        try {
            try {
                f.sender.sendTask(task, "user") { throw CancellationException("stopped") }
                fail("cancellation swallowed")
            } catch (_: CancellationException) { }
            // Close/reopen the actual DataStore without deleting the persisted queue.
            f.queues.forAccount("user").close()
            val restartedQueues = SmsQueueStorage(f.context)
            val restartedRepo = SmsRepository(restartedQueues, f.settings, f.api, f.app, f.accounts)
            try {
                val restarted = SmsSender(f.context, restartedRepo)
                restarted.sendTask(task, "user") { fail("uncertain submission must not resend") }
                assertTrue(restartedRepo.synchronizeBeforeReady("user").isSuccess)
                assertTrue(f.reports.isEmpty())
                assertTrue(restartedQueues.forAccount("user").outgoing.first().single().submissionPending)
            } finally { restartedQueues.forAccount("user").close() }
        } finally { f.close() }
    }
}
