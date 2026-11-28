package io.github.pavelshe11.smsagent.data

import au.com.dius.pact.consumer.junit.PactProviderRule
import au.com.dius.pact.consumer.junit.PactVerification
import au.com.dius.pact.consumer.dsl.PactDslWithProvider
import au.com.dius.pact.core.model.RequestResponsePact
import au.com.dius.pact.core.model.annotations.Pact
import io.github.pavelshe11.smsagent.di.createGatewayHttpClient
import io.mockk.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import org.junit.Assert.*
import org.junit.Rule
import org.junit.Test

class GatewayRestPactTest {
    @get:Rule val provider = PactProviderRule("SMS Gateway", this)
    private val storage = mockk<AppStorage>(relaxed = true)
    private val settings = mockk<AccountSettingsStorage>()
    private val token = "contract-device"
    private val sms = "11111111-1111-4111-8111-111111111111"

    @Pact(consumer = "SmsAgent", provider = "SMS Gateway")
    fun unauthorized(builder: PactDslWithProvider) = interaction(builder, "unknown device token", 401)

    @Pact(consumer = "SmsAgent", provider = "SMS Gateway")
    fun unavailable(builder: PactDslWithProvider) = interaction(builder, "device lookup unavailable", 503)

    private fun interaction(builder: PactDslWithProvider, state: String, status: Int): RequestResponsePact {
        val request = """{"items":[{"sms_id":"$sms","status":"sent","status_at":"1970-01-01T00:00:01.001Z"}]}"""
        return builder.given(state).uponReceiving("agent status batch: $state")
            .path("/sms/statuses").method("POST").headers(mapOf("X-Device-Token" to token))
            .body(request, "application/json").willRespondWith().status(status).toPact()
    }

    @Test @PactVerification(value = ["SMS Gateway"], fragment = "unauthorized")
    fun rejectsUnknownDevice() = verifyBinding(1)

    @Test @PactVerification(value = ["SMS Gateway"], fragment = "unavailable")
    fun preservesBindingOnStorageFailure() = verifyBinding(0)

    private fun verifyBinding(clearCalls: Int) = runBlocking {
        every { storage.activeUserId } returns MutableStateFlow("contract-account")
        createGatewayHttpClient(storage, settings).use { client ->
            val api = GatewayApiClient(client)
            val items = listOf(PendingSmsStatus(sms, status = SmsStatus.SENT, statusAt = 1001))
            assertTrue(api.updateSmsStatuses(items, token, provider.url).isFailure)
            coVerify(exactly = clearCalls) { storage.clearBound("contract-account", any()) }
        }
    }
}
