package io.github.pavelshe11.smsagent.data

import kotlinx.serialization.json.Json
import kotlinx.serialization.encodeToString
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
    fun `new record stays blocked until submitted and submission is idempotent`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("submission.json"))
        try {
            queue.add("sms-1", "+7000", "hi", statusAt = 1000)
            val pending = queue.item("sms-1")!!
            assertTrue(pending.submissionPending)
            assertFalse(pending.synced)
            assertFalse(pending.readyToSync)

            queue.markSubmitted("sms-1")
            val submitted = pending.copy(submissionPending = false)
            assertEquals(submitted, queue.item("sms-1"))
            assertTrue(queue.item("sms-1")!!.readyToSync)
            queue.markSubmitted("sms-1")
            assertEquals(submitted, queue.item("sms-1"))

            queue.confirmSynced("sms-1", SmsStatus.ON_DEVICE)
            queue.markSubmitted("sms-1")
            assertTrue(queue.item("sms-1")!!.synced)
            assertFalse(queue.item("sms-1")!!.readyToSync)
        } finally {
            queue.close()
        }
    }

    @Test
    fun `submission never recreates a missing or confirmed report`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("missing.json"))
        try {
            queue.markSubmitted("missing")
            assertTrue(queue.isEmpty())
            queue.add("sms-1", "+7000", "hi")
            queue.updateStatus("sms-1", SmsStatus.SENT, null, 1)
            queue.confirmSynced("sms-1", SmsStatus.SENT)
            queue.markSubmitted("sms-1")
            assertTrue(queue.isEmpty())
        } finally {
            queue.close()
        }
    }

    @Test
    fun `early callbacks and errors release submission without later downgrade`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("early.json"))
        try {
            for (status in listOf(SmsStatus.SENT, SmsStatus.DELIVERED, SmsStatus.SEND_ERROR, SmsStatus.DELIVERY_ERROR)) {
                val id = status.name
                queue.add(id, "+7000", "hi", statusAt = 1000)
                queue.updateStatus(id, status, "result", 1, statusAt = 2000)
                val result = queue.item(id)!!
                assertFalse(result.submissionPending)
                assertTrue(result.readyToSync)
                queue.markSubmitted(id)
                assertEquals(result, queue.item(id))
                assertEquals(2000L, result.statusAt)
                assertEquals(1, result.simSlot)
            }
        } finally {
            queue.close()
        }
    }

    @Test
    fun `duplicates preserve submission gate before and after acceptance`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("duplicates.json"))
        try {
            queue.add("sms-1", "+7000", "hi")
            assertFalse(queue.add("sms-1", "+7000", "hi"))
            assertTrue(queue.item("sms-1")!!.submissionPending)
            assertFalse(queue.item("sms-1")!!.readyToSync)
            queue.markSubmitted("sms-1")
            queue.confirmSynced("sms-1", SmsStatus.ON_DEVICE)
            assertFalse(queue.add("sms-1", "+7000", "hi"))
            assertFalse(queue.item("sms-1")!!.submissionPending)
            assertTrue(queue.item("sms-1")!!.readyToSync)
        } finally {
            queue.close()
        }
    }

    @Test
    fun `submission gate survives restart and legacy records remain eligible`() = runTest {
        val file = tempFolder.newFile("restart-submission.json")
        var queue = SmsQueue.open(file)
        queue.add("blocked", "+7000", "hi")
        queue.add("submitted", "+7000", "hi")
        queue.markSubmitted("submitted")
        val beforeRestart = queue.outgoing.first()
        queue.close()
        queue = SmsQueue.open(file)
        try {
            assertEquals(beforeRestart, queue.outgoing.first())
            assertTrue(queue.item("blocked")!!.submissionPending)
            assertFalse(queue.item("blocked")!!.readyToSync)
            assertFalse(queue.item("submitted")!!.submissionPending)
            assertTrue(queue.item("submitted")!!.readyToSync)
        } finally {
            queue.close()
        }
        val legacyFile = tempFolder.newFile("legacy-submission.json")
        legacyFile.writeText("""{"outgoing":[{"smsId":"old","status":"on_device","createdAt":1000}]}""")
        queue = SmsQueue.open(legacyFile)
        try {
            assertFalse(queue.item("old")!!.submissionPending)
            assertTrue(queue.item("old")!!.readyToSync)
        } finally {
            queue.close()
        }
    }

    @Test
    fun `confirmation cannot acknowledge a blocked record`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("blocked-confirmation.json"))
        try {
            queue.add("sms-1", "+7000", "hi")
            val pending = queue.item("sms-1")!!
            queue.confirmSynced("sms-1", SmsStatus.ON_DEVICE)
            assertEquals(pending, queue.item("sms-1"))
        } finally {
            queue.close()
        }
    }

    @Test
    fun `legacy processing queue keeps identity and time and writes on_device`() = runTest {
        val file = tempFolder.newFile("legacy-processing.json")
        file.writeText("""{"outgoing":[{"smsId":"old","status":"processing","createdAt":1000,"statusAt":1200,"synced":true}]}""")
        val queue = SmsQueue.open(file)
        val item = queue.item("old")!!
        assertEquals(SmsStatus.ON_DEVICE, item.status)
        assertEquals(0, item.status.rank)
        assertTrue(item.status.isPending)
        assertEquals(1200L, item.statusAt)
        assertTrue(item.synced)
        assertEquals("\"on_device\"", Json.encodeToString(item.status))
        queue.close()
    }

    @Test
    fun `status times survive restart duplicates and confirmation`() = runTest {
        val file = tempFolder.newFile("times.json")
        var queue = SmsQueue.open(file)
        queue.add("sms-1", "+7000", "hi", statusAt = 1000)
        queue.markSubmitted("sms-1")
        queue.confirmSynced("sms-1", SmsStatus.ON_DEVICE)
        queue.add("sms-1", "+7000", "hi", statusAt = 2000)
        assertEquals(1000L, queue.item("sms-1")!!.statusAt)
        queue.updateStatus("sms-1", SmsStatus.SENT, null, 0, statusAt = 3000)
        queue.addIncoming(PendingIncomingSms("+7000", "incoming", statusAt = 4000))
        queue.close()

        queue = SmsQueue.open(file)
        queue.updateStatus("sms-1", SmsStatus.SENT, null, 0, statusAt = 4500)
        assertEquals(3000L, queue.item("sms-1")!!.statusAt)
        assertEquals(4000L, queue.incoming.first().single().statusAt)
        queue.confirmSynced("sms-1", SmsStatus.SENT)
        queue.addReport("sms-1", SmsStatus.DELIVERED, null, 0, statusAt = 5000)
        assertEquals(5000L, queue.item("sms-1")!!.statusAt)
        queue.close()
    }

    @Test
    fun `legacy queue records keep unknown status time`() = runTest {
        val file = tempFolder.newFile("legacy.json")
        file.writeText("""{"outgoing":[{"smsId":"old","status":"sent","createdAt":1000}],"incoming":[{"correspondentPhoneNumber":"+7000","message":"hi"}]}""")
        val queue = SmsQueue.open(file)
        assertNull(queue.item("old")!!.statusAt)
        assertNull(queue.incoming.first().single().statusAt)
        queue.close()
    }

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
        val before = System.currentTimeMillis()
        queue.add("sms-1", phone = "+7000", text = "hi")
        assertTrue(queue.item("sms-1")!!.statusAt!! in before..System.currentTimeMillis())
        assertFalse(queue.item("sms-1")!!.synced)

        queue.markSubmitted("sms-1")
        queue.confirmSynced("sms-1", SmsStatus.ON_DEVICE)
        assertTrue(queue.item("sms-1")!!.synced)
    }

    @Test
    fun `updateStatus drops synced and stores the sim slot`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.add("sms-1", phone = "+7000", text = "hi")
        queue.markSubmitted("sms-1")
        queue.confirmSynced("sms-1", SmsStatus.ON_DEVICE)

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
    fun `a confirmed sent record leaves the queue`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.add("sms-1", phone = "+7000", text = "hi")

        queue.updateStatus("sms-1", SmsStatus.SENT, error = null, simSlot = 0)
        // Работа закончена, отчитываться больше не о чем: держать запись до ответа
        // оператора значило бы копить её ради callback'а, который может не прийти.
        queue.confirmSynced("sms-1", SmsStatus.SENT)
        assertNull(queue.item("sms-1"))
    }

    @Test
    fun `an unconfirmed sent record stays in the queue`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.add("sms-1", phone = "+7000", text = "hi")

        // Нет сети: статус на сервер не уехал — телефон обязан помнить, что должен отчитаться.
        queue.updateStatus("sms-1", SmsStatus.SENT, error = null, simSlot = 0)
        assertEquals(SmsStatus.SENT, queue.item("sms-1")!!.status)
        assertFalse(queue.item("sms-1")!!.synced)
    }

    @Test
    fun `a confirmed on_device record stays in the queue`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.add("sms-1", phone = "+7000", text = "hi")

        // ON_DEVICE — работа в полёте и окно дедупа: запись обязана жить.
        queue.markSubmitted("sms-1")
        queue.confirmSynced("sms-1", SmsStatus.ON_DEVICE)
        assertTrue(queue.item("sms-1")!!.synced)
        assertEquals(SmsStatus.ON_DEVICE, queue.item("sms-1")!!.status)
    }

    @Test
    fun `addReport recreates a record at the tail`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.add("old", phone = "+7000", text = "hi")

        queue.addReport("late", SmsStatus.DELIVERED, error = null, simSlot = 1)

        val ids = queue.outgoing.first().map { it.smsId }
        // В ХВОСТ, к самым старым: отчёт не должен лезть вперёд работы.
        assertEquals(listOf("old", "late"), ids)
    }

    @Test
    fun `a recreated record carries the report without the message body`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.addReport("late", SmsStatus.DELIVERY_ERROR, error = "boom", simSlot = 1, phone = "+7000")

        val item = queue.item("late")!!
        assertEquals(SmsStatus.DELIVERY_ERROR, item.status)
        assertEquals("boom", item.error)
        assertEquals(1, item.simSlot)
        // Телефон intent несёт — экрану очереди нечего показывать вместо него. Текст нет:
        // extras PendingIntent живут в системном процессе до срабатывания, а delivered
        // может не сработать никогда.
        assertEquals("+7000", item.phone)
        assertEquals("", item.text)
        assertFalse(item.synced)
        assertTrue(item.readyToSync)
    }

    @Test
    fun `addReport does not duplicate an existing record`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.add("sms-1", phone = "+7000", text = "hi")

        // Запись ещё на месте (sent не успел уехать) — работает обычный путь updateStatus,
        // воссоздание тут не должно ни дублировать её, ни затирать тело сообщения.
        queue.addReport("sms-1", SmsStatus.DELIVERED, error = null, simSlot = 0)

        assertEquals(1, queue.outgoing.first().count { it.smsId == "sms-1" })
        assertEquals("hi", queue.item("sms-1")!!.text)
        assertEquals(SmsStatus.ON_DEVICE, queue.item("sms-1")!!.status)
    }

    @Test
    fun `the queue has no length limit`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))

        // Прежний MAX_OUTGOING = 50 молча выбрасывал самую старую запись, а вместе с ней —
        // защиту от повторной отправки (§17, §18). Предел держит сервер, не файл.
        repeat(120) { queue.add("sms-$it", phone = "+7000", text = "hi") }

        assertEquals(120, queue.outgoing.first().size)
        assertFalse(queue.add("sms-0", phone = "+7000", text = "hi"))
    }

    @Test
    fun `a duplicate task makes the record unsynced again`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.add("sms-1", phone = "+7000", text = "hi")
        // Подтверждённый SENT удалил бы запись (§17) — дедуп имеет смысл проверять, пока
        // запись ещё жива, то есть на подтверждённом ON_DEVICE.
        queue.markSubmitted("sms-1")
        queue.confirmSynced("sms-1", SmsStatus.ON_DEVICE)

        // Сервер переоткрыл задачу — значит текущего статуса он не знает.
        assertFalse(queue.add("sms-1", phone = "+7000", text = "hi"))
        assertFalse(queue.item("sms-1")!!.synced)
        assertEquals(SmsStatus.ON_DEVICE, queue.item("sms-1")!!.status)
    }

    @Test
    fun `dropIncoming removes only the prefix that was sent`() = runTest {
        val queue = SmsQueue.open(tempFolder.newFile("queue.json"))
        queue.addIncoming(PendingIncomingSms("+7000", "first", sim = null))
        queue.addIncoming(PendingIncomingSms("+7001", "second", sim = null))

        // Пока батч из двух записей висел в сети, приёмник дописал третью в хвост.
        val sent = queue.incoming.first()
        queue.addIncoming(PendingIncomingSms("+7002", "arrived while sending", sim = null))
        queue.dropIncoming(sent.size)

        assertEquals(listOf("arrived while sending"), queue.incoming.first().map { it.message })
    }
}
