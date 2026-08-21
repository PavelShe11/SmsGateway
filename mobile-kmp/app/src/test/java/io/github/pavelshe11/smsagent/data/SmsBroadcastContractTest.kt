package io.github.pavelshe11.smsagent.data

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test

class SmsBroadcastContractTest {

    @Test
    fun `different sms ids produce different report uris`() {
        val a = SmsBroadcastContract.reportUri(SmsBroadcastContract.ACTION_SENT, "sms-1")
        val b = SmsBroadcastContract.reportUri(SmsBroadcastContract.ACTION_SENT, "sms-2")
        assertNotEquals(a, b)
    }

    @Test
    fun `sent and delivered uris of the same sms differ`() {
        val sent = SmsBroadcastContract.reportUri(SmsBroadcastContract.ACTION_SENT, "sms-1")
        val delivered = SmsBroadcastContract.reportUri(SmsBroadcastContract.ACTION_DELIVERED, "sms-1")
        assertNotEquals(sent, delivered)
    }

    /**
     * Регрессия на прежнюю схему requestCode = smsId.hashCode() и +1 для delivered.
     * "Aa".hashCode() == 2112, "Ab".hashCode() == 2113 — то есть delivered-код одной SMS
     * совпадал с sent-кодом другой, и getBroadcast вернул бы существующий PendingIntent
     * с чужим sms_id: отчёт уехал бы не по той SMS.
     */
    @Test
    fun `ids that collided under the old request code scheme now differ`() {
        assertEquals("Aa".hashCode() + 1, "Ab".hashCode())

        val deliveredOfAa = SmsBroadcastContract.reportUri(SmsBroadcastContract.ACTION_DELIVERED, "Aa")
        val sentOfAb = SmsBroadcastContract.reportUri(SmsBroadcastContract.ACTION_SENT, "Ab")
        assertNotEquals(deliveredOfAa, sentOfAb)
    }

    @Test
    fun `the uri is stable for the same input`() {
        // PendingIntent пересоздаётся при переотправке задачи — Uri обязан совпасть,
        // иначе FLAG_ONE_SHOT выдал бы второй живой интент на ту же SMS.
        assertEquals(
            SmsBroadcastContract.reportUri(SmsBroadcastContract.ACTION_SENT, "sms-1"),
            SmsBroadcastContract.reportUri(SmsBroadcastContract.ACTION_SENT, "sms-1"),
        )
    }
}
