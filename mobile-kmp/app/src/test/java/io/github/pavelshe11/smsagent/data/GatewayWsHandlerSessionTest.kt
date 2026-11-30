package io.github.pavelshe11.smsagent.data

import io.github.pavelshe11.smsagent.repository.AccountRepository
import io.mockk.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import org.junit.Assert.*
import org.junit.Test

class GatewayWsHandlerSessionTest {
    @Test fun `frame admitted for A stays in A when active account changes before route`() = runTest {
        val sender = mockk<SmsSender>(relaxed = true)
        val accounts = mockk<AccountRepository>()
        val storage = mockk<AppStorage>()
        val active = MutableStateFlow<String?>("A")
        val settings = mutableMapOf("A" to AccountSettings(), "B" to AccountSettings())
        every { storage.activeUserId } returns active
        coEvery { accounts.updateForAccount(any(), any()) } coAnswers {
            val id = firstArg<String>()
            settings[id] = secondArg<(AccountSettings) -> AccountSettings>()(settings.getValue(id))
        }
        val router = GatewayWsHandler(sender, accounts).buildRouter("A")
        // The session's eligibility check admitted the frame while A was active.
        assertEquals("A", active.value)
        active.value = "B"
        val client = mockk<GatewayWsClient>()
        suspend fun route(event: String, data: String) = router.route(
            IncomingWsMessage(event, Json.parseToJsonElement(data)), client,
        )
        route("task:send_sms", """{"sms_id":"sms-A","message":"a","correspondent_phone_number":"+7000","to_sim":0}""")
        route("server:config", """{"name":"Phone A","panel_url":"https://a.example","queue_capacity":17}""")
        route("server:device_state", """{"is_active":false}""")
        verify(exactly = 1) { sender.send(match { it.smsId == "sms-A" }, "A") }
        verify(exactly = 0) { sender.send(any(), "B") }
        assertEquals("Phone A", settings.getValue("A").deviceName)
        assertFalse(settings.getValue("A").isSendingEnabled)
        assertEquals(AccountSettings(), settings.getValue("B"))
    }
}
