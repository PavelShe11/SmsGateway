package io.github.pavelshe11.smsagent.data

import android.app.role.RoleManager
import android.content.Context
import android.os.PowerManager
import io.mockk.every
import io.mockk.mockk
import io.mockk.verify
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class BackgroundPermissionTest {
    @Test
    fun readsCurrentSystemValueInsteadOfCaching() {
        val packageName = "io.github.pavelshe11.smsagent"
        val context = mockk<Context>()
        val power = mockk<PowerManager>()
        every { context.packageName } returns packageName
        every { context.getSystemService(PowerManager::class.java) } returns power
        every { power.isIgnoringBatteryOptimizations(packageName) } returnsMany
            listOf(false, true, false)
        val checker = SmsPermissionChecker(context)
        assertFalse(checker.isBackgroundOperationAllowed())
        assertTrue(checker.isBackgroundOperationAllowed())
        assertFalse(checker.isBackgroundOperationAllowed())
        verify(exactly = 0) { context.getSystemService(RoleManager::class.java) }
    }

    @Test
    fun missingServiceDoesNotCountAsAllowed() {
        val context = mockk<Context>()
        every { context.getSystemService(PowerManager::class.java) } returns null
        assertFalse(SmsPermissionChecker(context).isBackgroundOperationAllowed())
    }
}
