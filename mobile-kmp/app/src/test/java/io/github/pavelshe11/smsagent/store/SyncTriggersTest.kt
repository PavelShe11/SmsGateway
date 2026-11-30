package io.github.pavelshe11.smsagent.store

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import io.github.pavelshe11.smsagent.data.PendingSmsStatus
import io.github.pavelshe11.smsagent.data.SmsStatus
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.flow.take
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.currentTime
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.seconds

@OptIn(ExperimentalCoroutinesApi::class)
class SyncTriggersTest {

    @Test
    fun `opening submission gate wakes worker even when status is unchanged`() = runTest {
        val outgoing = MutableStateFlow(listOf(PendingSmsStatus("sms", status = SmsStatus.ON_DEVICE, submissionPending = true)))
        val wakeups = mutableListOf<Long>()
        val job = launch {
            syncTriggers(outgoing, emptyFlow<Unit>(), retry = 1.hours).collect { wakeups += this@runTest.currentTime }
        }
        advanceTimeBy(2.seconds)
        runCurrent()
        assertEquals(1, wakeups.size)
        outgoing.value = outgoing.value.map { it.copy(submissionPending = false) }
        advanceTimeBy(2.seconds)
        runCurrent()
        job.cancel()
        assertEquals(2, wakeups.size)
        assertTrue(wakeups.last() < 1.hours.inWholeMilliseconds)
    }

    @Test
    fun `the ticker wakes the worker even when the queues never change`() = runTest {
        // Запрос, упавший по сети, очередь не меняет — без тикера повторить его было бы некому.
        val wakeups = syncTriggers(emptyFlow<Unit>(), emptyFlow<Unit>(), retry = 15.seconds).take(3).toList()

        assertEquals(3, wakeups.size)
    }

    @Test
    fun `a queue change wakes the worker without waiting for the ticker`() = runTest {
        val incoming = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
        val wakeups = mutableListOf<Long>()
        val job = launch {
            syncTriggers(emptyFlow<Unit>(), incoming, retry = 1.hours).collect { wakeups += this@runTest.currentTime }
        }

        advanceTimeBy(2.seconds)
        runCurrent()
        assertEquals(listOf(2_000L), wakeups)

        incoming.emit(Unit)
        advanceTimeBy(2.seconds)
        runCurrent()
        job.cancel()

        assertEquals(2, wakeups.size)
        assertTrue(wakeups.last() < 1.hours.inWholeMilliseconds)
    }
}
