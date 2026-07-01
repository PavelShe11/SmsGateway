package io.github.pavelshe11.mobile_kmp.receiver

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import io.github.pavelshe11.mobile_kmp.appGraph
import io.github.pavelshe11.mobile_kmp.service.GatewayForegroundService
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED) return
        val pendingResult = goAsync()
        CoroutineScope(SupervisorJob() + Dispatchers.IO).launch {
            try {
                val requested = context.appGraph.storage.connectionRequested.first()
                if (requested) {
                    context.startForegroundService(Intent(context, GatewayForegroundService::class.java))
                }
            } finally {
                pendingResult.finish()
            }
        }
    }
}