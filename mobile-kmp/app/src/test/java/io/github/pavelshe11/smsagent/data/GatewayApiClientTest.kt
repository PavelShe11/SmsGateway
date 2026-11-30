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
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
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
    fun `status events carry their original UTC time and legacy time stays absent`() = runTest {
        val bodies = mutableListOf<String>()
        val client = HttpClient(MockEngine { request ->
            bodies += (request.body as TextContent).text
            respond("""{"results":[]}""", HttpStatusCode.OK, headersOf(HttpHeaders.ContentType, "application/json"))
        }) {
            install(ContentNegotiation) { json(Json { ignoreUnknownKeys = true }) }
            defaultRequest { contentType(ContentType.Application.Json) }
        }
        val api = GatewayApiClient(client)
        val items = listOf(
            PendingSmsStatus("new", status = SmsStatus.DELIVERED, statusAt = 1001),
            PendingSmsStatus("old", status = SmsStatus.SENT),
        )
        api.updateSmsStatuses(items, "t", "http://localhost/api").getOrThrow()
        api.updateSmsStatuses(items, "t", "http://localhost/api").getOrThrow()
        api.sendSmsAll(listOf(PendingIncomingSms("+7000", "hi", statusAt = 2002)), "t", "http://localhost/api").getOrThrow()
        assertEquals(bodies[0], bodies[1])
        val statuses = Json.parseToJsonElement(bodies[0]).jsonObject["items"]!!.jsonArray
        assertEquals("1970-01-01T00:00:01.001Z", statuses[0].jsonObject["status_at"]!!.jsonPrimitive.content)
        assertTrue(statuses[1].jsonObject["status_at"] == null)
        val incoming = Json.parseToJsonElement(bodies[2]).jsonObject["items"]!!.jsonArray.single()
        assertEquals("1970-01-01T00:00:02.002Z", incoming.jsonObject["status_at"]!!.jsonPrimitive.content)
        client.close()
    }

    @Test
    fun `only known successful outcomes count as confirmed`() = runTest {
        val body = """{"results":[
            {"sms_id":"a","result":"applied"},{"sms_id":"b","result":"conflict"},
            {"sms_id":"c","result":"already_handed"},{"sms_id":"d","result":"rejected"},
            {"sms_id":"e","result":"future_result"},{"sms_id":"f","result":"not_found"}]}"""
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
