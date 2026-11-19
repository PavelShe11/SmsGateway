package io.github.pavelshe11.smsagent.service

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationChannelCompat
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.app.ServiceCompat
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.data.GatewaySnapshot
import io.github.pavelshe11.smsagent.receiver.NotificationActionReceiver
import io.github.pavelshe11.smsagent.store.GatewayState
import io.github.pavelshe11.smsagent.store.UnbindPhase
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.debounce
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import androidx.core.net.toUri
import kotlin.time.Duration.Companion.milliseconds

class GatewayForegroundService : Service() {

    companion object {
        private const val CHANNEL_ID    = "gateway_channel"
        const val NOTIFICATION_ID       = 1
        private const val DRAIN_NOTIFICATION_ID = 2
    }

    private val scope   = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private var dotJob: Job? = null
    private var dotCount = 1
    private val lifetimeDecision = MutableStateFlow<GatewayLifetimeDecision?>(null)

    override fun onCreate() {
        super.onCreate()
        createNotificationChannel()
        val initial = buildNotification(appGraph.gatewayStore.state)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(NOTIFICATION_ID, initial, ServiceInfo.FOREGROUND_SERVICE_TYPE_REMOTE_MESSAGING)
        } else {
            startForeground(NOTIFICATION_ID, initial)
        }
        val stateFlow = appGraph.gatewayStore.stateFlow(scope)
        observeLifetime(stateFlow)
        observeState(stateFlow)
    }

    private fun observeLifetime(stateFlow: Flow<GatewayState>) {
        val store = appGraph.gatewayStore
        val snapshots = appGraph.storage.gatewaySnapshot
        val inputs = combine(snapshots, stateFlow) { snapshot, state ->
            GatewayLifetimeInput(snapshot, state.unbindPhase, state.drainingSessionsCount)
        }.distinctUntilChanged()
        scope.launch {
            gatewayLifetimeDecisions(inputs) {
                withContext(Dispatchers.IO) { appGraph.accountRepository.accountIds }
            }.collect { decision ->
                val snapshot = snapshots.first()
                val state = store.state
                if (decision.input == GatewayLifetimeInput(snapshot, state.unbindPhase, state.drainingSessionsCount)) {
                    lifetimeDecision.value = decision
                    if (!decision.keepRunning) stopSelf()
                }
            }
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int = START_STICKY

    override fun onDestroy() {
        dotJob?.cancel()
        scope.cancel()
        notificationManager().cancel(DRAIN_NOTIFICATION_ID)
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun observeState(stateFlow: Flow<GatewayState>) {
        scope.launch {
            combine(stateFlow, appGraph.storage.gatewaySnapshot, lifetimeDecision, ::NotificationState)
                .debounce(750.milliseconds)
                .collect { applyState(it) }
        }
    }

    private data class NotificationState(
        val state: GatewayState,
        val snapshot: GatewaySnapshot,
        val decision: GatewayLifetimeDecision?,
    )

    private fun applyState(notification: NotificationState) {
        val (state, snapshot, decision) = notification
        val queueCount = decision
            ?.takeIf { it.input == GatewayLifetimeInput(snapshot, state.unbindPhase, state.drainingSessionsCount) }
            ?.orphanedQueueCount
        val drainCount = maxOf(state.drainingSessionsCount, queueCount ?: 0).takeIf { it > 0 }
        val detaching = state.unbindPhase == UnbindPhase.IN_PROGRESS || state.unbindPhase == UnbindPhase.DONE
        val showConnection = state.connectionRequested || (snapshot.connectionRequested && !detaching)
        val nm = notificationManager()
        if (!showConnection || drainCount == null) {
            nm.cancel(DRAIN_NOTIFICATION_ID)
        }
        when {
            showConnection && state.isConnected -> {
                stopDotAnimation()
                nm.notify(NOTIFICATION_ID, buildConnectedNotification(state))
            }
            showConnection -> {
                startDotAnimationIfNeeded()
            }
            drainCount != null || queueCount == null || detaching -> {
                stopDotAnimation()
                nm.notify(NOTIFICATION_ID, buildDrainingNotification(drainCount))
            }
            else -> {
                stopDotAnimation()
                nm.notify(NOTIFICATION_ID, buildDisconnectedNotification())
            }
        }
        if (showConnection && drainCount != null) {
            nm.notify(DRAIN_NOTIFICATION_ID, buildDrainingNotification(drainCount, secondary = true))
        }
    }

    private fun startDotAnimationIfNeeded() {
        if (dotJob?.isActive == true) return
        dotCount = 1
        dotJob = scope.launch(start = CoroutineStart.UNDISPATCHED) {
            while (true) {
                notificationManager().notify(NOTIFICATION_ID, buildConnectingNotification(dotCount))
                dotCount = dotCount % 3 + 1
                delay(1_000.milliseconds)
            }
        }
    }

    private fun stopDotAnimation() {
        dotJob?.cancel()
        dotJob = null
    }

    private fun buildNotification(state: GatewayState): Notification = when {
        state.connectionRequested && state.isConnected -> buildConnectedNotification(state)
        state.connectionRequested      -> buildConnectingNotification(1)
        else -> buildDrainingNotification(state.drainingSessionsCount.takeIf { it > 0 })
    }

    private fun buildConnectingNotification(dots: Int): Notification =
        baseBuilder()
            .setContentTitle(getString(R.string.notification_connecting, ".".repeat(dots)))
            .setContentText(deviceLine())
            .setOngoing(true)
            .addAction(disconnectAction())
            .build()

    private fun buildConnectedNotification(state: GatewayState): Notification {
        val queueText = if (state.queueCapacity > 0) {
            getString(R.string.permissions_progress, state.queueCount, state.queueCapacity)
        } else {
            state.queueCount.toString()
        }
        val sendingText = if (state.isSendingEnabled) getString(R.string.notification_sending_enabled) else getString(R.string.notification_sending_disabled)

        return baseBuilder()
            .setContentTitle(getString(R.string.notification_connected))
            .setContentText(getString(R.string.notification_queue, queueText, sendingText))
            .setSubText(deviceLine(state))
            .setOngoing(true)
            .addAction(disconnectAction())
            .build()
    }

    private fun buildDisconnectedNotification(): Notification =
        baseBuilder()
            .setContentTitle(getString(R.string.notification_disconnected))
            .setContentText(deviceLine())
            .addAction(connectAction())
            .build()

    private fun buildDrainingNotification(count: Int?, secondary: Boolean = false): Notification =
        baseBuilder(group = if (secondary) "gateway_drain" else "gateway_foreground")
            .setContentTitle(getString(R.string.notification_draining))
            .setContentText(count?.let { getString(R.string.notification_drain_count, it) })
            .setOngoing(true)
            .build()


    private fun contentIntent(): PendingIntent {
        val intent = Intent(Intent.ACTION_VIEW, "smsagent://home".toUri()).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP
        }
        return PendingIntent.getActivity(this, 2, intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }

    private fun baseBuilder(group: String = "gateway_foreground") = NotificationCompat.Builder(this, CHANNEL_ID)
        .setGroup(group)
        .setSmallIcon(R.drawable.ic_status_bar)
        .setContentIntent(contentIntent())
        .setPriority(NotificationCompat.PRIORITY_LOW)

    private fun deviceLine(state: GatewayState = appGraph.gatewayStore.state): String {
        val name = state.deviceName.ifEmpty { getString(R.string.notification_device_fallback) }
        val id   = state.agentId.ifEmpty { getString(R.string.value_missing) }
        return getString(R.string.notification_device_line, name, id)
    }

    private fun connectAction(): NotificationCompat.Action {
        val pi = PendingIntent.getBroadcast(
            this, 1,
            Intent(this, NotificationActionReceiver::class.java).apply {
                action = NotificationActionReceiver.ACTION_CONNECT
            },
            PendingIntent.FLAG_IMMUTABLE,
        )
        return NotificationCompat.Action.Builder(0, getString(R.string.notification_connect), pi).build()
    }

    private fun disconnectAction(): NotificationCompat.Action {
        val pi = PendingIntent.getBroadcast(
            this, 0,
            Intent(this, NotificationActionReceiver::class.java).apply {
                action = NotificationActionReceiver.ACTION_DISCONNECT
            },
            PendingIntent.FLAG_IMMUTABLE,
        )
        return NotificationCompat.Action.Builder(0, getString(R.string.notification_disconnect), pi).build()
    }

    private fun notificationManager() = getSystemService(NotificationManager::class.java)

    private fun createNotificationChannel() {
        val channel = NotificationChannelCompat.Builder(CHANNEL_ID, NotificationManagerCompat.IMPORTANCE_LOW)
            .setName(getString(R.string.app_name))
            .setDescription(getString(R.string.notification_channel_description))
            .build()
        NotificationManagerCompat.from(this).createNotificationChannel(channel)
    }
}
