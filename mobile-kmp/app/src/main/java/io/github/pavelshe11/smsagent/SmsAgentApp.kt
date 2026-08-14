package io.github.pavelshe11.smsagent

import android.app.Application
import android.app.NotificationManager
import android.content.Context
import android.content.Intent
import android.util.Log
import androidx.core.content.ContextCompat
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.ProcessLifecycleOwner
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import dev.zacsweers.metro.createGraphFactory
import io.github.pavelshe11.smsagent.di.AppGraph
import io.github.pavelshe11.smsagent.service.GatewayForegroundService
import kotlinx.coroutines.launch

class SmsAgentApp : Application() {

    lateinit var graph: AppGraph

    override fun onCreate() {
        super.onCreate()
        Log.d("SmsAgentApp", "onCreate")
        graph = createGraphFactory<AppGraph.Factory>().create(this)
        observeConnectionState()
        observeDeviceBound()
    }

    private fun observeDeviceBound() {
        val lifecycleOwner = ProcessLifecycleOwner.get()
        lifecycleOwner.lifecycleScope.launch {
            lifecycleOwner.repeatOnLifecycle(Lifecycle.State.CREATED) {
                graph.storage.activeUserId.collect { userId ->
                    if (userId == null) {
                        getSystemService(NotificationManager::class.java)
                            .cancel(GatewayForegroundService.NOTIFICATION_ID)
                    }
                }
            }
        }
    }

    private fun observeConnectionState() {
        val lifecycleOwner = ProcessLifecycleOwner.get()
        val connectionRequested = graph.storage.connectionRequested
        lifecycleOwner.lifecycleScope.launch {
            lifecycleOwner.repeatOnLifecycle(Lifecycle.State.STARTED) {
                connectionRequested.collect { requested ->
                    if (requested && graph.smsPermissionChecker.isSmsGranted()) {
                        ContextCompat.startForegroundService(
                            this@SmsAgentApp,
                            Intent(this@SmsAgentApp, GatewayForegroundService::class.java),
                        )
                    } else if (requested) {
                        graph.storage.saveConnectionRequested(false)
                    }
                }
            }
        }
        lifecycleOwner.lifecycleScope.launch {
            lifecycleOwner.repeatOnLifecycle(Lifecycle.State.CREATED) {
                connectionRequested.collect { requested ->
                    if (!requested) {
                        stopService(Intent(this@SmsAgentApp, GatewayForegroundService::class.java))
                    }
                }
            }
        }
    }
}

val Context.appGraph: AppGraph
    get() = when (this) {
        is SmsAgentApp -> graph
        else -> applicationContext.appGraph
    }
