package io.github.pavelshe11.smsagent.repository

import io.github.pavelshe11.smsagent.data.RateLimitedException
import io.github.pavelshe11.smsagent.data.UnauthorizedException
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.currentTime
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.time.Duration.Companion.seconds

@OptIn(ExperimentalCoroutinesApi::class)
class RetryOnRateLimitTest {

    @Test
    fun `waits retry-after and repeats the same call until it passes`() = runTest {
        var calls = 0
        val result = retryOnRateLimit {
            calls++
            if (calls < 3) Result.failure(RateLimitedException(2.seconds)) else Result.success("ok")
        }

        assertEquals("ok", result.getOrNull())
        assertEquals(3, calls)
        assertEquals(4_000L, currentTime) // две паузы по 2 с виртуального времени
    }

    @Test
    fun `other failures return at once`() = runTest {
        var calls = 0
        val result = retryOnRateLimit {
            calls++
            Result.failure<Unit>(UnauthorizedException())
        }

        assertTrue(result.exceptionOrNull() is UnauthorizedException)
        assertEquals(1, calls)
    }
}
