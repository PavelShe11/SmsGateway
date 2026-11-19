package io.github.pavelshe11.smsagent.repository

import androidx.datastore.core.DataStore
import io.github.pavelshe11.smsagent.data.*
import io.mockk.*
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.advanceTimeBy
import kotlin.time.Duration.Companion.seconds
import org.junit.Assert.*
import org.junit.Test

@OptIn(kotlinx.coroutines.ExperimentalCoroutinesApi::class)
class SmsRepositoryReadyTest {
    private val queues = mockk<SmsQueueStorage>()
    private val queue = mockk<SmsQueue>()
    private val settings = mockk<AccountSettingsStorage>()
    private val account = mockk<DataStore<AccountSettings>>()
    private val api = mockk<GatewayApiClient>()
    private val items = MutableStateFlow(listOf(PendingSmsStatus("one", status = SmsStatus.ON_DEVICE)))
    private val repo = SmsRepository(queues, settings, api, mockk(relaxed = true), mockk())

    init {
        coEvery { queues.forAccount("user") } returns queue
        coEvery { settings.forAccount("user") } returns account
        every { account.data } returns MutableStateFlow(AccountSettings(deviceToken = "token", serverUrl = "http://server/api"))
        every { queue.outgoing } returns items
        coEvery { queue.confirmSynced(any(), any()) } coAnswers {
            items.value = items.value.map { if (it.smsId == firstArg<String>()) it.copy(synced = true) else it }
        }
    }

    @Test fun `network failure is not a successful flush`() = runTest {
        coEvery { api.updateSmsStatuses(any(), any(), any()) } returns Result.failure(IllegalStateException("offline"))
        assertTrue(repo.flush("user").isFailure)
        assertFalse(items.value.single().synced)
        assertEquals(QueueTransfer(retryPending = true), repo.queueTransfers.value["user"])
    }

    @Test fun `partial acknowledgement confirms only known items and fails barrier`() = runTest {
        items.value = items.value + PendingSmsStatus("two", status = SmsStatus.SENT)
        coEvery { api.updateSmsStatuses(any(), any(), any()) } returns Result.success(setOf("one"))
        assertTrue(repo.flush("user").isFailure)
        assertTrue(items.value.first().synced)
        assertFalse(items.value.last().synced)
        assertEquals(QueueTransfer(retryPending = true), repo.queueTransfers.value["user"])
    }

    @Test fun `confirmed on_device and incoming do not block ready`() = runTest {
        coEvery { api.updateSmsStatuses(any(), any(), any()) } returns Result.success(setOf("one"))
        assertTrue(repo.synchronizeBeforeReady("user").isSuccess)
        assertTrue(items.value.single().synced)
        assertTrue(repo.queueTransfers.value.isEmpty())
        coVerify(exactly = 0) { api.sendSmsAll(any(), any(), any()) }
        coVerify(exactly = 0) { queue.incoming }
    }

    @Test fun `empty outgoing queue allows ready without a request`() = runTest {
        items.value = emptyList()
        assertTrue(repo.synchronizeBeforeReady("user").isSuccess)
        assertTrue(repo.queueTransfers.value.isEmpty())
        coVerify(exactly = 0) { api.updateSmsStatuses(any(), any(), any()) }
    }

    @Test fun `blocked submission allows ready without acknowledging or changing it`() = runTest {
        items.value = listOf(items.value.single().copy(submissionPending = true))
        assertTrue(repo.synchronizeBeforeReady("user").isSuccess)
        assertTrue(items.value.single().submissionPending)
        assertFalse(items.value.single().synced)
        coVerify(exactly = 0) { api.updateSmsStatuses(any(), any(), any()) }
        coVerify(exactly = 0) { queue.confirmSynced(any(), any()) }
    }

    @Test fun `ready confirms eligible reports alongside a blocked submission`() = runTest {
        items.value = listOf(items.value.single().copy(submissionPending = true), PendingSmsStatus("two", status = SmsStatus.SENT))
        coEvery { api.updateSmsStatuses(any(), any(), any()) } coAnswers {
            assertEquals(listOf("two"), firstArg<List<PendingSmsStatus>>().map { it.smsId })
            Result.success(setOf("two"))
        }
        assertTrue(repo.synchronizeBeforeReady("user").isSuccess)
        assertFalse(items.value.first().synced)
        assertTrue(items.value.last().synced)
        coVerify(exactly = 1) { api.updateSmsStatuses(any(), any(), any()) }
    }

    @Test fun `syncAll skips blocked outgoing but still delivers incoming`() = runTest {
        items.value = listOf(items.value.single().copy(submissionPending = true))
        every { queue.incoming } returns MutableStateFlow(listOf(PendingIncomingSms("123", "hello")))
        coEvery { api.sendSmsAll(any(), any(), any()) } returns Result.success(Unit)
        coEvery { queue.dropIncoming(1) } just Runs
        assertTrue(repo.syncAll("user").isSuccess)
        coVerify(exactly = 0) { api.updateSmsStatuses(any(), any(), any()) }
        coVerify(exactly = 1) { api.sendSmsAll(any(), any(), any()) }
    }

    @Test fun `rate limit delays the barrier until acknowledgement`() = runTest {
        coEvery { api.updateSmsStatuses(any(), any(), any()) } returnsMany listOf(
            Result.failure(RateLimitedException(3.seconds)), Result.success(setOf("one")),
        )
        val job = launch { assertTrue(repo.synchronizeBeforeReady("user").isSuccess) }
        runCurrent()
        assertEquals(QueueTransfer(retryPending = true), repo.queueTransfers.value["user"])
        advanceTimeBy(3000)
        job.join()
        assertTrue(repo.queueTransfers.value.isEmpty())
        assertEquals(3000L, testScheduler.currentTime)
        assertTrue(items.value.single().synced)
    }

    @Test fun `barrier rereads statuses added while a batch was in flight`() = runTest {
        var calls = 0
        coEvery { api.updateSmsStatuses(any(), any(), any()) } coAnswers {
            calls++
            if (calls == 1) items.value += PendingSmsStatus("two", status = SmsStatus.SENT)
            Result.success(firstArg<List<PendingSmsStatus>>().mapTo(mutableSetOf()) { it.smsId })
        }
        assertTrue(repo.synchronizeBeforeReady("user").isSuccess)
        assertEquals(2, calls)
        assertTrue(items.value.all { it.synced })
    }

    @Test fun `cancellation propagates`() = runTest {
        coEvery { api.updateSmsStatuses(any(), any(), any()) } returns Result.failure(CancellationException("cancelled"))
        try { repo.flush("user"); fail("cancellation swallowed") } catch (_: CancellationException) { }
        assertTrue(repo.queueTransfers.value.isEmpty())
    }

    @Test fun `transfer is active only while request is running`() = runTest {
        val release = CompletableDeferred<Unit>()
        coEvery { api.updateSmsStatuses(any(), any(), any()) } coAnswers {
            release.await()
            Result.success(setOf("one"))
        }
        val job = launch { assertTrue(repo.flush("user").isSuccess) }
        runCurrent()
        assertEquals(QueueTransfer(requesting = true), repo.queueTransfers.value["user"])
        release.complete(Unit)
        job.join()
        assertTrue(repo.queueTransfers.value.isEmpty())
    }

    @Test fun `cancelling an in flight coroutine clears activity`() = runTest {
        val release = CompletableDeferred<Unit>()
        coEvery { api.updateSmsStatuses(any(), any(), any()) } coAnswers {
            release.await()
            Result.success(setOf("one"))
        }
        val job = launch { repo.flush("user") }
        runCurrent()
        assertEquals(QueueTransfer(requesting = true), repo.queueTransfers.value["user"])
        job.cancelAndJoin()
        assertTrue(repo.queueTransfers.value.isEmpty())
        assertFalse(items.value.single().synced)
    }

    @Test fun `incoming transfer reports actual request activity`() = runTest {
        items.value = emptyList()
        val incoming = MutableStateFlow(listOf(PendingIncomingSms("123", "hello")))
        every { queue.incoming } returns incoming
        coEvery { queue.dropIncoming(1) } coAnswers { incoming.value = emptyList() }
        val release = CompletableDeferred<Unit>()
        coEvery { api.sendSmsAll(any(), any(), any()) } coAnswers {
            release.await()
            Result.success(Unit)
        }
        val job = launch { assertTrue(repo.syncAll("user").isSuccess) }
        runCurrent()
        assertEquals(QueueTransfer(requesting = true), repo.queueTransfers.value["user"])
        release.complete(Unit)
        job.join()
        assertTrue(repo.queueTransfers.value.isEmpty())
        assertTrue(incoming.value.isEmpty())
    }

    @Test fun `finishing another account does not clear the first account activity`() = runTest {
        val otherQueue = mockk<SmsQueue>()
        coEvery { queues.forAccount("other") } returns otherQueue
        coEvery { settings.forAccount("other") } returns account
        every { otherQueue.outgoing } returns MutableStateFlow(listOf(PendingSmsStatus("two", status = SmsStatus.SENT)))
        coEvery { otherQueue.confirmSynced("two", SmsStatus.SENT) } just Runs
        val release = CompletableDeferred<Unit>()
        coEvery { api.updateSmsStatuses(any(), any(), any()) } coAnswers {
            val chunk = firstArg<List<PendingSmsStatus>>()
            if (chunk.single().smsId == "one") release.await()
            Result.success(chunk.mapTo(mutableSetOf()) { it.smsId })
        }
        val first = launch { assertTrue(repo.flush("user").isSuccess) }
        runCurrent()
        assertTrue(repo.flush("other").isSuccess)
        assertEquals(mapOf("user" to QueueTransfer(requesting = true)), repo.queueTransfers.value)
        release.complete(Unit)
        first.join()
        assertTrue(repo.queueTransfers.value.isEmpty())
    }

    @Test fun `thrown request exception becomes a retryable failure`() = runTest {
        coEvery { api.updateSmsStatuses(any(), any(), any()) } throws IllegalStateException("offline")
        assertTrue(repo.flush("user").isFailure)
        assertEquals(QueueTransfer(retryPending = true), repo.queueTransfers.value["user"])
    }
}
