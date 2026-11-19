package io.github.pavelshe11.smsagent.receiver

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import androidx.core.content.ContextCompat
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.service.GatewayForegroundService
import io.github.pavelshe11.smsagent.service.hasGatewayWork
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED) return
        val pendingResult = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            try {
                val appGraph = context.appGraph
                val snapshot = appGraph.storage.gatewaySnapshot.first()
                if (appGraph.hasGatewayWork(snapshot)) {
                    ContextCompat.startForegroundService(
                        context,
                        Intent(context, GatewayForegroundService::class.java),
                    )
                }
            } finally {
                pendingResult.finish()
            }
        }
    }
}
