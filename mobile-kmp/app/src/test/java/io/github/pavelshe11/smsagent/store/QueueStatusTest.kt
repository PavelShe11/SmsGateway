package io.github.pavelshe11.smsagent.store

import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.data.PendingIncomingSms
import io.github.pavelshe11.smsagent.data.PendingSmsStatus
import io.github.pavelshe11.smsagent.data.SmsStatus
import io.github.pavelshe11.smsagent.repository.QueueTransfer
import org.junit.Assert.*
import org.junit.Test

class QueueStatusTest {
    private val pending = GatewayState(outgoingQueue = listOf(
        PendingSmsStatus("one", status = SmsStatus.SENT),
    ))

    @Test fun `queue contents do not imply activity`() {
        assertEquals(QueueStatus.OFFLINE, queueStatus(pending, QueueTransfer()))
        assertEquals(QueueStatus.WAITING,
            queueStatus(pending.copy(isConnected = true), QueueTransfer()))
    }

    @Test fun `request before websocket ready is still active`() {
        assertEquals(QueueStatus.SYNCING,
            queueStatus(pending, QueueTransfer(requesting = true)))
        assertEquals(QueueStatus.SYNCING,
            queueStatus(GatewayState(), QueueTransfer(requesting = true)))
    }

    @Test fun `failed request waits without pulse`() {
        val status = queueStatus(pending.copy(isConnected = true), QueueTransfer(retryPending = true))
        assertEquals(QueueStatus.RETRY, status)
        assertFalse(status.pulse)
    }

    @Test fun `confirmed sms awaits phone rather than server`() {
        val state = pending.copy(queueCount = 1, outgoingQueue = pending.outgoingQueue.map {
            it.copy(status = SmsStatus.ON_DEVICE, synced = true)
        })
        assertEquals(QueueStatus.SMS_PENDING, queueStatus(state, QueueTransfer()))
        assertEquals(QueueStatus.SMS_PAUSED,
            queueStatus(state.copy(isSendingEnabled = false), QueueTransfer()))
    }

    @Test fun `empty queue is idle and only syncing pulses`() {
        assertEquals(QueueStatus.IDLE, queueStatus(GatewayState(), QueueTransfer()))
        assertEquals(listOf(QueueStatus.SYNCING), QueueStatus.entries.filter { it.pulse })
        assertEquals(R.string.queue_status_syncing, QueueStatus.SYNCING.labelRes)
    }

    @Test fun `incoming alone waits for connection or retry without pulse`() {
        val incoming = GatewayState(incomingQueue = listOf(PendingIncomingSms("123", "hello")))
        assertEquals(QueueStatus.OFFLINE, queueStatus(incoming, QueueTransfer()))
        assertEquals(QueueStatus.WAITING,
            queueStatus(incoming.copy(isConnected = true), QueueTransfer()))
        assertEquals(QueueStatus.RETRY,
            queueStatus(incoming.copy(isConnected = true), QueueTransfer(retryPending = true)))
        assertFalse(queueStatus(incoming, QueueTransfer()).pulse)
    }

    @Test fun `connection retry and completion update the same queue status`() {
        val connected = pending.copy(isConnected = true)
        val statuses = listOf(
            queueStatus(pending, QueueTransfer()),
            queueStatus(connected, QueueTransfer()),
            queueStatus(connected, QueueTransfer(requesting = true)),
            queueStatus(connected, QueueTransfer(retryPending = true)),
            queueStatus(connected, QueueTransfer(requesting = true)),
            queueStatus(connected.copy(outgoingQueue = emptyList()), QueueTransfer()),
        )
        assertEquals(listOf(QueueStatus.OFFLINE, QueueStatus.WAITING, QueueStatus.SYNCING,
            QueueStatus.RETRY, QueueStatus.SYNCING, QueueStatus.IDLE), statuses)
        assertEquals(QueueStatus.OFFLINE, queueStatus(pending, QueueTransfer()))
        assertFalse(queueStatus(pending, QueueTransfer()).pulse)
    }

    @Test fun `acknowledged on device sms ends sync while awaiting phone`() {
        val state = pending.copy(queueCount = 1, outgoingQueue = pending.outgoingQueue.map {
            it.copy(status = SmsStatus.ON_DEVICE, synced = true)
        })
        assertEquals(QueueStatus.SYNCING, queueStatus(state, QueueTransfer(requesting = true)))
        assertEquals(QueueStatus.SMS_PENDING, queueStatus(state, QueueTransfer()))
        assertFalse(queueStatus(state, QueueTransfer()).pulse)
    }
}
