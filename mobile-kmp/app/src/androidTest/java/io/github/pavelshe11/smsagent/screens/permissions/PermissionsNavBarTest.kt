package io.github.pavelshe11.smsagent.screens.permissions

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.assertWidthIsEqualTo
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.unit.dp
import androidx.test.platform.app.InstrumentationRegistry
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.ui.theme.SmsAgentTheme
import org.junit.Rule
import org.junit.Test

class PermissionsNavBarTest {
    private val context get() = InstrumentationRegistry.getInstrumentation().targetContext

    @get:Rule val compose = createComposeRule()

    @Test
    fun changingPageScrollsSelectedTabIntoView() {
        val selectedIndex = mutableIntStateOf(0)
        val configs = listOf(
            PermissionsComponent.Config.Risk,
            PermissionsComponent.Config.Sms,
            PermissionsComponent.Config.Phone,
            PermissionsComponent.Config.Notifications,
            PermissionsComponent.Config.Default,
            PermissionsComponent.Config.Background,
            PermissionsComponent.Config.Review,
        )
        compose.setContent {
            SmsAgentTheme {
                Box(Modifier.width(280.dp)) {
                    PermissionsNavBar(configs, selectedIndex.intValue, {}, {})
                }
            }
        }

        compose.runOnIdle { selectedIndex.intValue = configs.lastIndex }
        compose.onNodeWithContentDescription(context.getString(R.string.permissions_review_tab)).assertIsSelected().assertIsDisplayed().assertWidthIsEqualTo(48.dp)

        compose.runOnIdle { selectedIndex.intValue = 0 }
        compose.onNodeWithContentDescription(context.getString(R.string.permissions_risk_tab)).assertIsSelected().assertIsDisplayed().assertWidthIsEqualTo(48.dp)
    }
}
