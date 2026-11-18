package io.github.pavelshe11.smsagent.screens.permissions

import android.content.ActivityNotFoundException
import android.content.ContextWrapper
import android.content.Intent
import android.provider.Settings
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class BackgroundSettingsTest {
    private class RecordingContext(
        private val failures: List<RuntimeException>,
    ) : ContextWrapper(InstrumentationRegistry.getInstrumentation().targetContext) {
        val calls = mutableListOf<Intent>()
        override fun startActivity(intent: Intent) {
            calls += intent
            failures.getOrNull(calls.lastIndex)?.let { throw it }
        }
    }

    @Test
    fun directRequestTargetsThisPackage() {
        val context = RecordingContext(emptyList())
        assertTrue(openBackgroundSettings(context))
        assertEquals(1, context.calls.size)
        assertEquals(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, context.calls.single().action)
        assertEquals("package:${context.packageName}", context.calls.single().dataString)
    }

    @Test
    fun unavailableRequestFallsBackToBatteryList() {
        val context = RecordingContext(listOf(ActivityNotFoundException()))
        assertTrue(openBackgroundSettings(context))
        assertEquals(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS, context.calls.last().action)
        assertNull(context.calls.last().data)
    }

    @Test
    fun deniedAndMissingScreensFallBackToAppDetails() {
        val context = RecordingContext(listOf(SecurityException(), ActivityNotFoundException()))
        assertTrue(openBackgroundSettings(context))
        assertEquals(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, context.calls.last().action)
        assertEquals("package:${context.packageName}", context.calls.last().dataString)
    }

    @Test
    fun allUnavailableReturnsFailure() {
        val context = RecordingContext(List(3) { ActivityNotFoundException() })
        assertFalse(openBackgroundSettings(context))
        assertEquals(3, context.calls.size)
    }

    @Test
    fun appDetailsTargetsThisPackage() {
        val context = RecordingContext(emptyList())
        assertTrue(openAppDetails(context))
        assertEquals(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, context.calls.single().action)
        assertEquals("package:${context.packageName}", context.calls.single().dataString)
    }

    @Test
    fun unavailableAppDetailsReturnsFailure() {
        assertFalse(openAppDetails(RecordingContext(listOf(SecurityException()))))
    }
}
