package io.github.pavelshe11.smsagent.data

import io.github.pavelshe11.smsagent.di.createGatewayHttpClient
import io.mockk.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.*
import org.junit.Assert.assertEquals
import org.junit.Assume.assumeNotNull
import org.junit.Test
import java.io.File
import java.util.UUID

internal fun observeLive(id: String, operation: String, expected: String, actual: String) {
    System.getenv("CONTRACT_OBSERVATIONS")?.let { path ->
        val row = buildJsonObject {
            put("id", id)
            put("operation", operation)
            put("expected", expected)
            put("actual", actual)
            put("result", if (actual == expected) "passed" else "mismatch")
        }
        File(path).appendText(row.toString() + "\n")
    }
    assertEquals(expected, actual)
}

class GatewayRestLiveContractTest {
    @Test fun incomingBatchAndBindingDuringStorageOutage() {
        val base = System.getenv("CONTRACT_API_URL")
        assumeNotNull(base)
        val token = requireNotNull(System.getenv("CONTRACT_DEVICE_TOKEN"))
        val container = requireNotNull(System.getenv("CONTRACT_DB_CONTAINER"))
        val storage = mockk<AppStorage>(relaxed = true)
        every { storage.activeUserId } returns MutableStateFlow("contract-account")
        val settings = mockk<AccountSettingsStorage>()
        val batch = listOf(PendingIncomingSms("+12025550100", UUID.randomUUID().toString()))
        fun docker(vararg args: String) {
            check(ProcessBuilder(listOf("docker") + args).inheritIO().start().waitFor() == 0)
        }
        runBlocking {
            createGatewayHttpClient(storage, settings).use { http ->
                val api = GatewayApiClient(http)
                api.sendSmsAll(batch, token, base!!).getOrThrow()
                observeLive("agent.receive.success", "Submit an incoming SMS batch", "accepted", "accepted")
                try {
                    docker("stop", "-t", "1", container)
                    val failure = api.sendSmsAll(batch, token, base).exceptionOrNull()
                    val actual = when (failure) {
                        null -> "success"
                        is UnauthorizedException -> "HTTP 401"
                        is IllegalStateException -> failure.message ?: throw failure
                        else -> throw failure
                    }
                    if (actual != "HTTP 503") {
                        observeLive("agent.receive.storage-unavailable", "Submit batch during DB outage", "HTTP 503", actual)
                    }
                    coVerify(exactly = 0) { storage.clearBound("contract-account", any()) }
                    observeLive("agent.receive.storage-unavailable", "Submit batch during DB outage; retain binding",
                        "HTTP 503, binding retained", "$actual, binding retained")
                } finally {
                    docker("start", container)
                    var ready = false
                    for (attempt in 1..60) {
                        val probe = ProcessBuilder("docker", "exec", container, "pg_isready", "-U", "postgres")
                            .redirectErrorStream(true).start()
                        if (probe.waitFor() == 0) { ready = true; break }
                        Thread.sleep(500)
                    }
                    check(ready) { "PostgreSQL did not recover" }
                }
            }
        }
    }
}
