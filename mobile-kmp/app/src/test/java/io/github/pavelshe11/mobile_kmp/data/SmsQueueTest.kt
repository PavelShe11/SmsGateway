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

        queue.add("sms-1", phone = "+7000", text = "hi")
        assertFalse(queue.isEmpty())

        queue.removeOutgoing("sms-1")
        queue.addIncoming(PendingIncomingSms("+7000", "hi", sim = null))
        assertFalse(queue.isEmpty())
    }

    @Test
    fun `add returns false for an smsId already in the queue`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))

        assertTrue(queue.add("sms-1", phone = "+7000", text = "hi"))
        assertFalse(queue.add("sms-1", phone = "+7000", text = "hi"))
        assertTrue(queue.add("sms-2", phone = "+7000", text = "hi"))
    }
}
