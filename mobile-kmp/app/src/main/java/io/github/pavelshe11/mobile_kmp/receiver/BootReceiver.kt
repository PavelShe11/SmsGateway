package io.github.pavelshe11.mobile_kmp.receiver

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import androidx.core.content.ContextCompat
import io.github.pavelshe11.mobile_kmp.appGraph
import io.github.pavelshe11.mobile_kmp.service.GatewayForegroundService
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED) return
        val pendingResult = goAsync()
        val appGraph = context.appGraph
        CoroutineScope(SupervisorJob() + Dispatchers.IO).launch {
            try {
                val requested = appGraph.storage.connectionRequested.first()
                if (!requested) return@launch
                val riskAccepted = appGraph.storage.riskAccepted.first()
                if (riskAccepted && appGraph.smsPermissionChecker.isSmsGranted()) {
                    withContext(Dispatchers.Main) {
                        ContextCompat.startForegroundService(
                            context,
                            Intent(context, GatewayForegroundService::class.java),
                        )
                    }
                } else {
                    appGraph.storage.saveConnectionRequested(false)
                }
            } finally {
                pendingResult.finish()
            }
        }
    }
}