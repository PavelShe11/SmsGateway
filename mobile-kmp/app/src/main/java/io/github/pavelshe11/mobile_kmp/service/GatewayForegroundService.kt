package io.github.pavelshe11.mobile_kmp.service

import android.app.Notification
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Intent
import android.net.Uri
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationChannelCompat
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.app.ServiceCompat
import com.arkivanov.mvikotlin.extensions.coroutines.stateFlow
import io.github.pavelshe11.mobile_kmp.R
import io.github.pavelshe11.mobile_kmp.appGraph
import io.github.pavelshe11.mobile_kmp.receiver.NotificationActionReceiver
import io.github.pavelshe11.mobile_kmp.store.GatewayStore
import io.github.pavelshe11.mobile_kmp.store.GatewayState
import io.github.pavelshe11.mobile_kmp.store.GatewayIntent
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.debounce
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import androidx.core.net.toUri
import kotlin.time.Duration.Companion.milliseconds

class GatewayForegroundService : Service() {

    companion object {
        private const val CHANNEL_ID    = "gateway_channel"
        const val NOTIFICATION_ID       = 1
    }

    private val scope   = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private var dotJob: Job? = null
    private var dotCount = 1

    override fun onCreate() {
        super.onCreate()
        createNotificationChannel()
        val initial = buildNotification(appGraph.gatewayStore.state)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(NOTIFICATION_ID, initial, ServiceInfo.FOREGROUND_SERVICE_TYPE_REMOTE_MESSAGING)
        } else {
            startForeground(NOTIFICATION_ID, initial)
        }
        
        scope.launch {
            val requested = appGraph.storage.connectionRequested.first()
            val activeUserId = appGraph.storage.activeUserId.first()
            val hasDraining = appGraph.accountRepository.accountIds.any { it != activeUserId }
            if (!requested && !hasDraining) { stopSelf(); return@launch }
            if (requested) appGraph.gatewayStore.accept(GatewayIntent.StartConnection)
            observeState()
        }
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int = START_STICKY

    override fun onDestroy() {
        appGraph.gatewayStore.accept(GatewayIntent.StopConnection)
        dotJob?.cancel()
        scope.cancel()
        ServiceCompat.stopForeground(this, ServiceCompat.STOP_FOREGROUND_REMOVE)
        super.onDestroy()
    }

    override fun onBind(intent: Intent?): IBinder? = null

    private fun observeState() {
        val stateFlow = appGraph.gatewayStore.stateFlow(scope)
        scope.launch {
            stateFlow
                .debounce(750.milliseconds)
                .collect { state -> applyState(state) }
        }
    }

    private fun applyState(state: GatewayState) {
        val nm = notificationManager()
        when {
            state.isConnected -> {
                stopDotAnimation()
                nm.notify(NOTIFICATION_ID, buildConnectedNotification(state))
            }
            state.connectionRequested -> {
                startDotAnimationIfNeeded()
            }
            state.drainingSessionsCount > 0 -> {
                stopDotAnimation()
                nm.notify(NOTIFICATION_ID, buildDrainingNotification(state.drainingSessionsCount))
            }
            else -> {
                stopDotAnimation()
                nm.notify(NOTIFICATION_ID, buildDisconnectedNotification())
            }
        }
    }

    private fun startDotAnimationIfNeeded() {
        if (dotJob?.isActive == true) return
        dotCount = 1
        dotJob = scope.launch {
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
        state.isConnected              -> buildConnectedNotification(state)
        state.connectionRequested      -> buildConnectingNotification(1)
        state.drainingSessionsCount > 0 -> buildDrainingNotification(state.drainingSessionsCount)
        else                           -> buildDisconnectedNotification()
    }

    private fun buildConnectingNotification(dots: Int): Notification =
        baseBuilder()
            .setContentTitle("Подключение" + ".".repeat(dots))
            .setContentText(deviceLine())
            .setOngoing(true)
            .build()

    private fun buildConnectedNotification(state: GatewayState): Notification {
        val queueText = if (state.queueCapacity > 0) {
            "${state.queueCount}/${state.queueCapacity}"
        } else {
            state.queueCount.toString()
        }
        val sendingText = if (state.isSendingEnabled) "отправка вкл" else "отправка выкл"

        return baseBuilder()
            .setContentTitle("Подключено")
            .setContentText("Очередь: $queueText · $sendingText")
            .setSubText(deviceLine(state))
            .setOngoing(true)
            .addAction(disconnectAction())
            .build()
    }

    private fun buildDisconnectedNotification(): Notification =
        baseBuilder()
            .setContentTitle("Не подключено")
            .setContentText(deviceLine())
            .addAction(connectAction())
            .build()

    private fun buildDrainingNotification(count: Int): Notification =
        baseBuilder()
            .setContentTitle("Завершается отвязка устройства")
            .setContentText("Досылается статусов: $count")
            .setOngoing(true)
            .build()


    private fun contentIntent(): PendingIntent {
        val intent = Intent(Intent.ACTION_VIEW, "smsgateway://home".toUri()).apply {
            flags = Intent.FLAG_ACTIVITY_SINGLE_TOP
        }
        return PendingIntent.getActivity(this, 2, intent, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }

    private fun baseBuilder() = NotificationCompat.Builder(this, CHANNEL_ID)
        .setSmallIcon(R.drawable.ic_status_bar)
        .setContentIntent(contentIntent())
        .setPriority(NotificationCompat.PRIORITY_LOW)

    private fun deviceLine(state: GatewayState = appGraph.gatewayStore.state): String {
        val name = state.deviceName.ifEmpty { "устройство" }
        val id   = state.agentId.ifEmpty { "—" }
        return "$name · $id"
    }

    private fun connectAction(): NotificationCompat.Action {
        val pi = PendingIntent.getBroadcast(
            this, 1,
            Intent(this, NotificationActionReceiver::class.java).apply {
                action = NotificationActionReceiver.ACTION_CONNECT
            },
            PendingIntent.FLAG_IMMUTABLE,
        )
        return NotificationCompat.Action.Builder(0, "Подключиться", pi).build()
    }

    private fun disconnectAction(): NotificationCompat.Action {
        val pi = PendingIntent.getBroadcast(
            this, 0,
            Intent(this, NotificationActionReceiver::class.java).apply {
                action = NotificationActionReceiver.ACTION_DISCONNECT
            },
            PendingIntent.FLAG_IMMUTABLE,
        )
        return NotificationCompat.Action.Builder(0, "Отключиться", pi).build()
    }

    private fun notificationManager() = getSystemService(NotificationManager::class.java)

    private fun createNotificationChannel() {
        val channel = NotificationChannelCompat.Builder(CHANNEL_ID, NotificationManagerCompat.IMPORTANCE_LOW)
            .setName("SMS Gateway")
            .setDescription("Поддерживает соединение с сервером")
            .build()
        NotificationManagerCompat.from(this).createNotificationChannel(channel)
    }
}
