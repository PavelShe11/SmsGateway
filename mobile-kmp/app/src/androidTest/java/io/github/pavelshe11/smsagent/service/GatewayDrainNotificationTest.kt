package io.github.pavelshe11.smsagent.service

import android.Manifest
import android.app.Notification
import android.app.NotificationManager
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.compose.foundation.layout.Box
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.ComposeTimeoutException
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import androidx.test.filters.SdkSuppress
import androidx.test.platform.app.InstrumentationRegistry
import com.arkivanov.mvikotlin.core.store.Reducer
import com.arkivanov.mvikotlin.core.store.Store
import com.arkivanov.mvikotlin.extensions.coroutines.CoroutineExecutor
import com.arkivanov.mvikotlin.main.store.DefaultStoreFactory
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.SmsAgentApp
import io.github.pavelshe11.smsagent.di.AppGraph
import io.github.pavelshe11.smsagent.store.GatewayIntent
import io.github.pavelshe11.smsagent.store.GatewayLabel
import io.github.pavelshe11.smsagent.store.GatewayState
import io.github.pavelshe11.smsagent.store.GatewayStore
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test

@SdkSuppress(minSdkVersion = 28)
class GatewayDrainNotificationTest {
    @get:Rule
    val compose = createComposeRule()

    private val instrumentation get() = InstrumentationRegistry.getInstrumentation()
    private val app get() = instrumentation.targetContext.applicationContext as SmsAgentApp
    private val notifications get() = app.getSystemService(NotificationManager::class.java)

    @Test
    fun foregroundAndDrainNotificationsFollowServiceModes() {
        assumeTrue("Notifications must be enabled", NotificationManagerCompat.from(app).areNotificationsEnabled())
        assumeTrue(
            "SEND_SMS must be granted",
            ContextCompat.checkSelfPermission(app, Manifest.permission.SEND_SMS) == PackageManager.PERMISSION_GRANTED,
        )
        val originalGraph = app.graph
        val storage = originalGraph.storage
        val saved = runBlocking { storage.gatewaySnapshot.first() }
        val riskAccepted = runBlocking { storage.riskAccepted.first() }
        val testUserId = "notification-test"
        val intent = Intent(app, GatewayForegroundService::class.java)
        val connected = GatewayState(connectionRequested = true, isConnected = true)
        val executor = NotificationTestExecutor()
        var stateStore: GatewayStore? = null
        compose.setContent { Box(Modifier) }
        try {
            compose.runOnIdle {
                val fake = object : GatewayStore,
                    Store<GatewayIntent, GatewayState, GatewayLabel> by DefaultStoreFactory().create(
                        name = null,
                        initialState = connected,
                        executorFactory = { executor },
                        reducer = Reducer { state -> state },
                    ) {}
                stateStore = fake
                app.graph = object : AppGraph by originalGraph {
                    override val gatewayStore = fake
                }
            }
            runBlocking {
                storage.saveRiskAccepted(true)
                if (saved.activeUserId == null) storage.saveBound(testUserId)
                else storage.saveConnectionRequested(true)
            }
            compose.runOnIdle { ContextCompat.startForegroundService(app, intent) }

            awaitNotifications(connected = true)
            compose.runOnIdle { executor.setState(connected.copy(drainingSessionsCount = 2)) }
            awaitNotifications(connected = true, drainCount = 2)

            compose.runOnIdle { executor.setState(connected) }
            awaitNotifications(connected = true)
            compose.runOnIdle { executor.setState(connected.copy(drainingSessionsCount = 2)) }
            awaitNotifications(connected = true, drainCount = 2)

            compose.runOnIdle { executor.setState(GatewayState(drainingSessionsCount = 2)) }
            runBlocking { storage.saveConnectionRequested(false) }
            awaitNotifications(connected = false, drainCount = 2)

            compose.runOnIdle { executor.setState(connected) }
            runBlocking { storage.saveConnectionRequested(true) }
            awaitNotifications(connected = true)

            runBlocking { storage.saveConnectionRequested(false) }
            compose.runOnIdle { executor.setState(GatewayState()) }
            compose.waitUntil(5_000) { activeNotifications().isEmpty() }
        } finally {
            try {
                compose.runOnIdle { app.stopService(intent) }
                compose.waitUntil(5_000) { activeNotifications().isEmpty() }
            } finally {
                compose.runOnIdle {
                    app.graph = originalGraph
                    stateStore?.dispose()
                }
                runBlocking {
                    if (saved.activeUserId == null) storage.clearBound(testUserId)
                    storage.saveConnectionRequested(saved.connectionRequested)
                    storage.saveRiskAccepted(riskAccepted)
                }
            }
        }
    }

    private fun awaitNotifications(connected: Boolean, drainCount: Int? = null) {
        val primaryTitle = app.getString(
            if (connected) R.string.notification_connected else R.string.notification_draining,
        )
        val drainTitle = app.getString(R.string.notification_draining)
        try {
            compose.waitUntil(5_000) {
                val active = activeNotifications()
                val primary = active[GatewayForegroundService.NOTIFICATION_ID]
                val secondary = active.values.singleOrNull { it !== primary }
                val expectSecondary = connected && drainCount != null
                primary?.title == primaryTitle &&
                    active.size == (if (expectSecondary) 2 else 1) &&
                    (!expectSecondary || secondary?.title == drainTitle)
            }
        } catch (error: ComposeTimeoutException) {
            val actual = activeNotifications().mapValues { it.value.title }
            throw AssertionError("Expected connected=$connected, drainCount=$drainCount, got $actual", error)
        }
        val active = activeNotifications()
        if (connected) {
            val primary = active.getValue(GatewayForegroundService.NOTIFICATION_ID)
            assertEquals(app.getString(R.string.notification_disconnect), primary.actions.single().title.toString())
        }
        if (drainCount != null) {
            val draining = active.values.single { it.title == drainTitle }
            assertEquals(
                app.getString(R.string.notification_drain_count, drainCount),
                draining.extras.getCharSequence(Notification.EXTRA_TEXT)?.toString(),
            )
            assertEquals(0, draining.actions?.size ?: 0)
            assertNotNull(draining.contentIntent)
        }
    }

    private fun activeNotifications(): Map<Int, Notification> = notifications.activeNotifications
        .filter {
            it.notification.channelId == "gateway_channel" &&
                (Build.VERSION.SDK_INT < 36 || it.notification.flags and Notification.FLAG_GROUP_SUMMARY == 0)
        }
        .associate { it.id to it.notification }

    private val Notification.title: String?
        get() = extras.getCharSequence(Notification.EXTRA_TITLE)?.toString()

    private class NotificationTestExecutor :
        CoroutineExecutor<GatewayIntent, Nothing, GatewayState, GatewayState, GatewayLabel>() {
        fun setState(state: GatewayState) = dispatch(state)
    }
}
