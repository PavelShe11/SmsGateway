package io.github.pavelshe11.smsagent.data

import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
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

        queue.updateStatus("sms-1", SmsStatus.DELIVERED, error = null, simSlot = 0)
        queue.confirmSynced("sms-1", SmsStatus.DELIVERED)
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

    private suspend fun SmsQueue.item(smsId: String) = outgoing.first().find { it.smsId == smsId }

    @Test
    fun `a fresh record is unsynced and confirmation marks it synced`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.add("sms-1", phone = "+7000", text = "hi")
        assertFalse(queue.item("sms-1")!!.synced)

        queue.confirmSynced("sms-1", SmsStatus.PROCESSING)
        assertTrue(queue.item("sms-1")!!.synced)
    }

    @Test
    fun `updateStatus drops synced and stores the sim slot`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.add("sms-1", phone = "+7000", text = "hi")
        queue.confirmSynced("sms-1", SmsStatus.PROCESSING)

        queue.updateStatus("sms-1", SmsStatus.SENT, error = null, simSlot = 1)
        assertFalse(queue.item("sms-1")!!.synced)
        assertEquals(1, queue.item("sms-1")!!.simSlot)

        // Ресивер не всегда может разрешить слот — уже сохранённый затирать нельзя.
        queue.updateStatus("sms-1", SmsStatus.DELIVERED, error = null, simSlot = null)
        assertEquals(1, queue.item("sms-1")!!.simSlot)
    }

    @Test
    fun `confirmation of an outdated status is ignored`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.add("sms-1", phone = "+7000", text = "hi")
        queue.updateStatus("sms-1", SmsStatus.SENT, error = null, simSlot = 0)

        // Пока PATCH с SENT был в сети, broadcast записал DELIVERED — подтверждение опоздало.
        queue.updateStatus("sms-1", SmsStatus.DELIVERED, error = null, simSlot = 0)
        queue.confirmSynced("sms-1", SmsStatus.SENT)

        assertFalse(queue.item("sms-1")!!.synced)
        assertEquals(SmsStatus.DELIVERED, queue.item("sms-1")!!.status)
    }

    @Test
    fun `a confirmed terminal record leaves the queue`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.add("sms-1", phone = "+7000", text = "hi")

        queue.updateStatus("sms-1", SmsStatus.SENT, error = null, simSlot = 0)
        queue.confirmSynced("sms-1", SmsStatus.SENT)
        // SENT не терминален: ждём отчёта о доставке, запись остаётся.
        assertTrue(queue.item("sms-1")!!.synced)

        queue.updateStatus("sms-1", SmsStatus.DELIVERED, error = null, simSlot = 0)
        queue.confirmSynced("sms-1", SmsStatus.DELIVERED)
        assertNull(queue.item("sms-1"))
    }

    @Test
    fun `a duplicate task makes the record unsynced again`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.add("sms-1", phone = "+7000", text = "hi")
        queue.updateStatus("sms-1", SmsStatus.SENT, error = null, simSlot = 0)
        queue.confirmSynced("sms-1", SmsStatus.SENT)

        // Сервер переоткрыл задачу — значит текущего статуса он не знает.
        assertFalse(queue.add("sms-1", phone = "+7000", text = "hi"))
        assertFalse(queue.item("sms-1")!!.synced)
        assertEquals(SmsStatus.SENT, queue.item("sms-1")!!.status)
    }
}
