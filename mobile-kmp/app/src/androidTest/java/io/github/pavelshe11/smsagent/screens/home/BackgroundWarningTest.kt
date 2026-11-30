package io.github.pavelshe11.smsagent.screens.home

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import io.github.pavelshe11.smsagent.store.GatewayState
import androidx.test.platform.app.InstrumentationRegistry
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.ui.theme.SmsAgentTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test

class BackgroundWarningTest {
    private val context get() = InstrumentationRegistry.getInstrumentation().targetContext

    @get:Rule
    val compose = createComposeRule()

    @Test
    fun missingBackgroundSettingWarnsButDoesNotDisableAgent() {
        var opened = 0
        showHome(mandatoryGranted = true, allGranted = false, backgroundAllowed = false) { opened++ }

        compose.onNodeWithText(context.getString(R.string.permissions_background_restricted), substring = true)
            .performScrollTo().assertIsDisplayed()
        compose.onNodeWithContentDescription(context.getString(R.string.home_start_agent)).assertIsEnabled()
        compose.onNodeWithText(context.getString(R.string.permissions_setup_action)).performScrollTo().performClick()
        compose.runOnIdle { assertEquals(1, opened) }
    }

    @Test
    fun mandatoryPermissionsTakePriorityAndDisableAgent() {
        showHome(mandatoryGranted = false, allGranted = false, backgroundAllowed = false)

        compose.onNodeWithText(context.getString(R.string.permissions_missing_required), substring = true)
            .performScrollTo().assertIsDisplayed()
        compose.onNodeWithText(context.getString(R.string.permissions_background_restricted), substring = true).assertDoesNotExist()
        compose.onNodeWithContentDescription(context.getString(R.string.home_start_agent)).assertIsNotEnabled()
    }

    @Test
    fun allGrantedHidesWarningAndEnablesAgent() {
        showHome(mandatoryGranted = true, allGranted = true, backgroundAllowed = true)

        compose.onNodeWithText(context.getString(R.string.permissions_setup_action)).assertDoesNotExist()
        compose.onNodeWithContentDescription(context.getString(R.string.home_start_agent)).assertIsEnabled()
    }

    private fun showHome(
        mandatoryGranted: Boolean,
        allGranted: Boolean,
        backgroundAllowed: Boolean,
        onShowPermissions: () -> Unit = {},
    ) {
        compose.setContent {
            SmsAgentTheme {
                HomeScreenContent(
                    state = GatewayState(),
                    mandatoryGranted = mandatoryGranted,
                    allGranted = allGranted,
                    backgroundAllowed = backgroundAllowed,
                    onShowPermissions = onShowPermissions,
                )
            }
        }
    }
}
