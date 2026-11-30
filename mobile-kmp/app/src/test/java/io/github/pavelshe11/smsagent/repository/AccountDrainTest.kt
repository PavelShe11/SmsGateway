package io.github.pavelshe11.smsagent.repository

import android.content.Context
import io.github.pavelshe11.smsagent.data.AccountSettings
import io.github.pavelshe11.smsagent.data.AccountSettingsStorage
import io.github.pavelshe11.smsagent.data.AppStorage
import io.github.pavelshe11.smsagent.data.GatewayApiClient
import io.github.pavelshe11.smsagent.data.SmsQueueStorage
import io.github.pavelshe11.smsagent.data.SmsStatus
import io.github.pavelshe11.smsagent.data.UnauthorizedException
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.MockRequestHandleScope
import io.ktor.client.engine.mock.respond
import io.ktor.client.plugins.HttpResponseValidator
import io.ktor.client.plugins.defaultRequest
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.client.request.HttpRequestData
import io.ktor.client.request.HttpResponseData
import io.ktor.http.ContentType
import io.ktor.http.contentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import io.ktor.serialization.kotlinx.json.json
import io.mockk.coEvery
import io.mockk.every
import io.mockk.mockk
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runTest
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class AccountDrainTest {
    @get:Rule val files = TemporaryFolder()
    private val activeUser = MutableStateFlow<String?>("connected")
    private val app = mockk<AppStorage> {
        every { activeUserId } returns activeUser
        coEvery { saveBound(any()) } coAnswers { activeUser.value = firstArg() }
    }

    private inner class Fixture(handler: suspend MockRequestHandleScope.(HttpRequestData) -> HttpResponseData) {
        private val context = mockk<Context> { every { filesDir } returns files.root }
        val settings = AccountSettingsStorage(context)
        val queues = SmsQueueStorage(context)
        val client = HttpClient(MockEngine(handler)) {
            install(ContentNegotiation) { json() }
            defaultRequest { contentType(ContentType.Application.Json) }
            HttpResponseValidator {
                validateResponse { if (it.status == HttpStatusCode.Unauthorized) throw UnauthorizedException() }
            }
        }
        private val api = GatewayApiClient(client)
        val accounts = AccountRepository(settings, api, queues, app)
        val sms = SmsRepository(queues, settings, api, app, accounts)

        suspend fun seed(userId: String, smsId: String, status: SmsStatus = SmsStatus.SENT) {
            accounts.updateForAccount(userId) {
                AccountSettings(deviceId = userId, deviceToken = "$userId-token", serverUrl = "http://$userId.example/api")
            }
            queues.forAccount(userId).add(smsId, "", "")
            queues.forAccount(userId).markSubmitted(smsId)
            if (status != SmsStatus.ON_DEVICE) sms.updateStatus(userId, smsId, status)
        }

        suspend fun close(vararg users: String) {
            client.close()
            for (user in users) {
                queues.forget(user)
                settings.forget(user)
            }
        }
    }

    private fun MockRequestHandleScope.jsonResponse(body: String, status: HttpStatusCode = HttpStatusCode.OK) =
        respond(body, status, headersOf(HttpHeaders.ContentType, "application/json"))

    private fun applied(vararg ids: String): String =
        ids.joinToString(prefix = """{"results":[""", postfix = "]}") { """{"sms_id":"$it","result":"applied"}""" }

    @Test
    fun `accounts use captured credentials and retry only outstanding statuses`() = runTest {
        val requests = mutableListOf<Pair<String, String?>>()
        var attemptsA = 0
        val f = Fixture { request ->
            requests += request.url.toString() to request.headers["X-Device-Token"]
            if (request.url.host == "b.example") {
                jsonResponse(applied("b1"))
            } else {
                when (++attemptsA) {
                    1 -> jsonResponse("{}", HttpStatusCode.ServiceUnavailable)
                    2 -> jsonResponse(applied("a1"))
                    else -> jsonResponse(applied("a2"))
                }
            }
        }
        try {
            f.seed("a", "a1")
            f.seed("a", "a2")
            f.seed("b", "b1")
            val aSession = f.accounts.startDraining("a")!!
            val bSession = f.accounts.startDraining("b")!!
            val queueA = f.queues.forAccount("a")

            assertTrue(f.sms.flush("a", aSession).isFailure)
            assertEquals(setOf("a1", "a2"), queueA.outgoing.first().map { it.smsId }.toSet())
            assertTrue(f.sms.flush("b", bSession).isSuccess)
            assertTrue(f.accounts.finishDraining("b", bSession, rejected = false))
            assertTrue(f.sms.flush("a", aSession).isFailure)
            assertEquals(listOf("a2"), queueA.outgoing.first().map { it.smsId })
            assertTrue(f.sms.flush("a", aSession).isSuccess)
            assertTrue(f.accounts.finishDraining("a", aSession, rejected = false))
            val a = "http://a.example/api/sms/statuses" to "a-token"
            val b = "http://b.example/api/sms/statuses" to "b-token"
            assertEquals(listOf(a, b, a, a), requests)
            assertEquals("connected", activeUser.value)
        } finally {
            f.close("a", "b")
        }
    }

    @Test
    fun `drain keeps unknown submission blocked and later sends callback result`() = runTest {
        var requests = 0
        val f = Fixture { requests++; jsonResponse(applied("a1")) }
        try {
            f.seed("a", "seed")
            val queue = f.queues.forAccount("a")
            queue.confirmSynced("seed", SmsStatus.SENT)
            f.sms.enqueue("a", "a1", "", "")
            val session = f.accounts.startDraining("a")!!
            assertTrue(f.sms.flush("a", session).isSuccess)
            assertEquals(0, requests)
            assertFalse(f.accounts.finishDraining("a", session, rejected = false))
            f.sms.updateStatus("a", "a1", SmsStatus.SEND_ERROR)
            assertTrue(f.sms.flush("a", session).isSuccess)
            assertEquals(1, requests)
            assertTrue(f.accounts.finishDraining("a", session, rejected = false))
        } finally { f.close("a") }
    }

    @Test
    fun `acknowledged on_device holds drain until the final status is acknowledged`() = runTest {
        val f = Fixture { jsonResponse(applied("a1")) }
        try {
            f.seed("a", "a1", SmsStatus.ON_DEVICE)
            val session = f.accounts.startDraining("a")!!
            assertTrue(f.sms.flush("a", session).isSuccess)
            assertTrue(f.queues.forAccount("a").outgoing.first().single().synced)
            assertFalse(f.accounts.finishDraining("a", session, rejected = false))
            f.sms.updateStatus("a", "a1", SmsStatus.SENT)
            assertFalse(f.accounts.finishDraining("a", session, rejected = false))
            assertTrue(f.sms.flush("a", session).isSuccess)
            assertTrue(f.accounts.finishDraining("a", session, rejected = false))
        } finally {
            f.close("a")
        }
    }

    @Test
    fun `late rejection and acknowledgement leave new binding and queue intact`() = runTest {
        for (reply in listOf(HttpStatusCode.Unauthorized, HttpStatusCode.OK)) {
            val requested = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            val f = Fixture { request ->
                if (request.url.host == "bind.example") {
                    jsonResponse("""{"device_id":"new","short_device_id":"new","device_token":"new-token","api_url":"http://new.example/api","user_id":"a"}""")
                } else {
                    requested.complete(Unit)
                    release.await()
                    jsonResponse(applied("a1"), reply)
                }
            }
            try {
                activeUser.value = "connected"
                f.seed("a", "a1")
                val session = f.accounts.startDraining("a")!!
                val oldPass = async { f.sms.flush("a", session) }
                requested.await()
                try {
                    assertTrue(f.accounts.bind("http://bind.example/connect", "Device", "android-id").isSuccess)
                    assertEquals("a", activeUser.value)
                } finally {
                    release.complete(Unit)
                }
                val result = oldPass.await()
                if (reply == HttpStatusCode.Unauthorized) {
                    assertTrue(result.exceptionOrNull() is UnauthorizedException)
                } else {
                    assertTrue(result.isSuccess)
                }
                assertTrue(f.accounts.finishDraining("a", session, rejected = reply == HttpStatusCode.Unauthorized))
                assertEquals("new-token", f.accounts.settingsForAccount("a").deviceToken)
                assertEquals("a1", f.queues.forAccount("a").outgoing.first().single().smsId)
            } finally {
                f.close("a")
            }
        }
    }
}
