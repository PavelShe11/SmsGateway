package io.github.pavelshe11.mobile_kmp.receiver

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import io.github.pavelshe11.mobile_kmp.appGraph
import io.github.pavelshe11.mobile_kmp.service.GatewayForegroundService
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_BOOT_COMPLETED) return
        val appGraph = context.appGraph
        if (!appGraph.smsPermissionChecker.isSmsGranted()) {
            val pendingResult = goAsync()
            CoroutineScope(SupervisorJob() + Dispatchers.IO).launch {
                try { appGraph.storage.saveConnectionRequested(false) }
                finally { pendingResult.finish() }
            }
            return
        }
        context.startForegroundService(Intent(context, GatewayForegroundService::class.java))
    }
}