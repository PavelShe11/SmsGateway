package io.github.pavelshe11.smsagent.data

import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.client.plugins.defaultRequest
import io.ktor.http.ContentType
import io.ktor.http.HttpStatusCode
import io.ktor.http.content.TextContent
import io.ktor.http.contentType
import io.ktor.serialization.kotlinx.json.json
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class GatewayApiClientTest {

    private fun clientRespondingWith(status: HttpStatusCode): HttpClient =
        HttpClient(MockEngine { respond("{}", status) }) {
            install(ContentNegotiation) { json(Json { ignoreUnknownKeys = true }) }
            defaultRequest { contentType(ContentType.Application.Json) }
        }

    private suspend fun patchStatus(status: HttpStatusCode) =
        GatewayApiClient(clientRespondingWith(status)).updateSmsStatus(
            smsId = "sms-1",
            status = SmsStatus.SENT,
            token = "t",
            baseUrl = "http://localhost/api",
        )

    @Test
    fun `409 means the server is already in a later state and counts as success`() = runTest {
        assertTrue(patchStatus(HttpStatusCode.Conflict).isSuccess)
    }

    @Test
    fun `other error statuses stay failures`() = runTest {
        assertTrue(patchStatus(HttpStatusCode.InternalServerError).isFailure)
        assertTrue(patchStatus(HttpStatusCode.NotFound).isFailure)
    }

    @Test
    fun `success stays success`() = runTest {
        assertTrue(patchStatus(HttpStatusCode.NoContent).isSuccess)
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
}
