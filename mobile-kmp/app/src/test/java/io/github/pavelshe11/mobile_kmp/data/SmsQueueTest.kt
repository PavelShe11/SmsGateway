package io.github.pavelshe11.mobile_kmp.data

import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class SmsQueueTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun `isEmpty is true only when both outgoing and incoming are empty`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        assertTrue(queue.isEmpty())

        queue.upsertOutgoing("sms-1", phone = "+7000", text = "hi", status = SmsStatus.SENT, error = null)
        assertFalse(queue.isEmpty())

        queue.removeOutgoing("sms-1")
        queue.addIncoming(PendingIncomingSms("+7000", "hi", sim = null))
        assertFalse(queue.isEmpty())
    }
}
