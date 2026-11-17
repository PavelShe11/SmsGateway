package io.github.pavelshe11.smsagent.repository

import androidx.datastore.core.DataStore
import io.github.pavelshe11.smsagent.data.*
import io.mockk.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.runTest
import kotlin.time.Duration.Companion.seconds
import org.junit.Assert.*
import org.junit.Test

class SmsRepositoryReadyTest {
    private val queues = mockk<SmsQueueStorage>()
    private val queue = mockk<SmsQueue>()
    private val settings = mockk<AccountSettingsStorage>()
    private val account = mockk<DataStore<AccountSettings>>()
    private val api = mockk<GatewayApiClient>()
    private val items = MutableStateFlow(listOf(PendingSmsStatus("one", status = SmsStatus.ON_DEVICE)))
    private val repo = SmsRepository(queues, settings, api, mockk(relaxed = true))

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
    }

    @Test fun `partial acknowledgement confirms only known items and fails barrier`() = runTest {
        items.value = items.value + PendingSmsStatus("two", status = SmsStatus.SENT)
        coEvery { api.updateSmsStatuses(any(), any(), any()) } returns Result.success(setOf("one"))
        assertTrue(repo.flush("user").isFailure)
        assertTrue(items.value.first().synced)
        assertFalse(items.value.last().synced)
    }

    @Test fun `confirmed on_device and incoming do not block ready`() = runTest {
        coEvery { api.updateSmsStatuses(any(), any(), any()) } returns Result.success(setOf("one"))
        assertTrue(repo.synchronizeBeforeReady("user").isSuccess)
        assertTrue(items.value.single().synced)
        coVerify(exactly = 0) { api.sendSmsAll(any(), any(), any()) }
        coVerify(exactly = 0) { queue.incoming }
    }

    @Test fun `empty outgoing queue allows ready without a request`() = runTest {
        items.value = emptyList()
        assertTrue(repo.synchronizeBeforeReady("user").isSuccess)
        coVerify(exactly = 0) { api.updateSmsStatuses(any(), any(), any()) }
    }

    @Test fun `rate limit delays the barrier until acknowledgement`() = runTest {
        coEvery { api.updateSmsStatuses(any(), any(), any()) } returnsMany listOf(
            Result.failure(RateLimitedException(3.seconds)), Result.success(setOf("one")),
        )
        assertTrue(repo.synchronizeBeforeReady("user").isSuccess)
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
    }
}
