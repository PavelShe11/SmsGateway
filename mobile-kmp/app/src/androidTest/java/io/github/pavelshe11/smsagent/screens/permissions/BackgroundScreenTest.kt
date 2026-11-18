package io.github.pavelshe11.smsagent.screens.permissions

import androidx.compose.ui.test.*
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.test.platform.app.InstrumentationRegistry
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.ui.theme.SmsAgentTheme
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test

class BackgroundScreenTest {
    private val context get() = InstrumentationRegistry.getInstrumentation().targetContext

    @get:Rule val compose = createComposeRule()

    @Test fun requestIsExplicitAndClickOpensSettings() {
        var requests = 0
        compose.setContent {
            SmsAgentTheme {
                BackgroundScreenContent(false, false, { requests++ }, {})
            }
        }
        compose.runOnIdle { assertEquals(0, requests) }
        compose.onNodeWithText(context.getString(R.string.permissions_background_action)).performScrollTo().performClick()
        compose.runOnIdle { assertEquals(1, requests) }
    }

    @Test fun grantedStateDoesNotRequestAgain() {
        compose.setContent {
            SmsAgentTheme { BackgroundScreenContent(true, false, {}, {}) }
        }
        compose.onAllNodesWithText(context.getString(R.string.permissions_status_granted)).assertCountEquals(2)
        compose.onNodeWithText(context.getString(R.string.permissions_background_action)).assertDoesNotExist()
    }

    @Test fun unavailableSettingsExplainManualPath() {
        compose.setContent {
            SmsAgentTheme { BackgroundScreenContent(false, true, {}, {}) }
        }
        compose.onNodeWithText(context.getString(R.string.permissions_background_settings_error))
            .performScrollTo().assertIsDisplayed()
    }
}
