package io.github.pavelshe11.smsagent.screens.permissions

import com.arkivanov.decompose.DefaultComponentContext
import com.arkivanov.essenty.lifecycle.LifecycleRegistry
import com.arkivanov.essenty.lifecycle.destroy
import com.arkivanov.mvikotlin.main.store.DefaultStoreFactory
import io.github.pavelshe11.smsagent.data.AppStorage
import io.mockk.every
import io.mockk.mockk
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import org.junit.Assert.assertEquals
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class BackgroundNavigationTest {
    @Test
    fun backgroundStepCanBeOpenedDirectlyAndSkipped() {
        val lifecycle = LifecycleRegistry()
        val storage = mockk<AppStorage>()
        every { storage.riskAccepted } returns flowOf(true)
        var finished = 0

        Dispatchers.setMain(UnconfinedTestDispatcher())
        try {
            val component = PermissionsComponent(
                DefaultComponentContext(lifecycle),
                PermissionsComponent.Config.Background,
                { finished++ },
                DefaultStoreFactory(),
                storage,
            )
            val pages = component.pages.value
            val configs = pages.items.map { it.configuration }
            assertEquals(1, configs.count { it == PermissionsComponent.Config.Background })
            assertEquals(PermissionsComponent.Config.Background, configs[pages.selectedIndex])
            assertEquals(PermissionsComponent.Config.Default, configs[pages.selectedIndex - 1])
            assertEquals(PermissionsComponent.Config.Review, configs[pages.selectedIndex + 1])

            component.goNext()
            assertEquals(PermissionsComponent.Config.Review, component.pages.value.items[component.pages.value.selectedIndex].configuration)
            component.finish()
            assertEquals(1, finished)
        } finally {
            lifecycle.destroy()
            Dispatchers.resetMain()
        }
    }

    @Test
    fun reviewCanJumpToBackground() {
        val lifecycle = LifecycleRegistry()
        val storage = mockk<AppStorage>()
        every { storage.riskAccepted } returns flowOf(true)

        Dispatchers.setMain(UnconfinedTestDispatcher())
        try {
            val component = PermissionsComponent(
                DefaultComponentContext(lifecycle),
                PermissionsComponent.Config.Review,
                {},
                DefaultStoreFactory(),
                storage,
            )
            val pages = component.pages.value
            val review = pages.items[pages.selectedIndex].instance as PermissionsComponent.Child.Review

            review.component.jumpActions.background()

            val updated = component.pages.value
            assertEquals(PermissionsComponent.Config.Background, updated.items[updated.selectedIndex].configuration)
        } finally {
            lifecycle.destroy()
            Dispatchers.resetMain()
        }
    }
}
