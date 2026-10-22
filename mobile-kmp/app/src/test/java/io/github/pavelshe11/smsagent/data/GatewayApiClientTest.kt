package io.github.pavelshe11.smsagent.data

import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.client.plugins.defaultRequest
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.content.TextContent
import io.ktor.http.contentType
import io.ktor.http.headersOf
import io.ktor.serialization.kotlinx.json.json
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.time.Duration.Companion.seconds

class GatewayApiClientTest {

    private fun clientRespondingWith(status: HttpStatusCode, body: String = "{}"): HttpClient =
        HttpClient(MockEngine { respond(body, status, headersOf(HttpHeaders.ContentType, "application/json")) }) {
            install(ContentNegotiation) { json(Json { ignoreUnknownKeys = true }) }
            defaultRequest { contentType(ContentType.Application.Json) }
        }

    private suspend fun postStatuses(status: HttpStatusCode, body: String = """{"results":[]}""") =
        GatewayApiClient(clientRespondingWith(status, body)).updateSmsStatuses(
            listOf(PendingSmsStatus(smsId = "sms-1", status = SmsStatus.SENT)),
            token = "t",
            baseUrl = "http://localhost/api",
        )

    @Test
    fun `everything except rejected counts as confirmed`() = runTest {
        val body = """{"results":[
            {"sms_id":"a","result":"applied"},{"sms_id":"b","result":"conflict"},
            {"sms_id":"c","result":"already_handed"},{"sms_id":"d","result":"rejected"}]}"""
        assertEquals(setOf("a", "b", "c"), postStatuses(HttpStatusCode.OK, body).getOrThrow())
    }

    @Test
    fun `error statuses stay failures`() = runTest {
        assertTrue(postStatuses(HttpStatusCode.InternalServerError).isFailure)
        assertTrue(postStatuses(HttpStatusCode.ServiceUnavailable).isFailure)
    }

    @Test
    fun `sendSmsAll posts the whole batch to sms receive`() = runTest {
        var path = ""
        var token: String? = null
        var body = ""
        val client = HttpClient(MockEngine { request ->
            path = request.url.encodedPath
            token = request.headers["X-Device-Token"]
            body = (request.body as TextContent).text
            respond("{}", HttpStatusCode.OK)
        }) {
            install(ContentNegotiation) { json(Json { ignoreUnknownKeys = true }) }
            defaultRequest { contentType(ContentType.Application.Json) }
        }

        val result = GatewayApiClient(client).sendSmsAll(
            listOf(
                PendingIncomingSms("+7000", "one", sim = null),
                PendingIncomingSms("+7001", "two", sim = null),
            ),
            token = "t",
            baseUrl = "http://localhost/api",
        )

        assertTrue(result.isSuccess)
        assertEquals("/api/sms/receive", path)
        assertEquals("t", token)
        assertTrue(body.contains("\"message\":\"one\""))
        assertTrue(body.contains("\"message\":\"two\""))
    }

    @Test
    fun `429 turns into RateLimitedException with the server retry-after`() = runTest {
        val client = HttpClient(MockEngine {
            respond("{}", HttpStatusCode.TooManyRequests, headersOf(HttpHeaders.RetryAfter, "3"))
        }) {
            install(ContentNegotiation) { json(Json { ignoreUnknownKeys = true }) }
            defaultRequest { contentType(ContentType.Application.Json) }
        }

        val error = GatewayApiClient(client).sendSmsAll(
            listOf(PendingIncomingSms("+7000", "one", sim = null)),
            token = "t",
            baseUrl = "http://localhost/api",
        ).exceptionOrNull()

        assertEquals(3.seconds, (error as RateLimitedException).retryAfter)
    }
}
