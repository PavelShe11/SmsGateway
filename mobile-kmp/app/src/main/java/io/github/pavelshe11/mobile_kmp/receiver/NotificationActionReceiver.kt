package io.github.pavelshe11.mobile_kmp.receiver

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import io.github.pavelshe11.mobile_kmp.appGraph
import io.github.pavelshe11.mobile_kmp.store.GatewayStore

class NotificationActionReceiver : BroadcastReceiver() {

    companion object {
        const val ACTION_CONNECT    = "io.github.pavelshe11.mobile_kmp.ACTION_CONNECT"
        const val ACTION_DISCONNECT = "io.github.pavelshe11.mobile_kmp.ACTION_DISCONNECT"
    }

    override fun onReceive(context: Context, intent: Intent) {
        when (intent.action) {
            ACTION_CONNECT    -> context.appGraph.gatewayStore.accept(GatewayStore.Intent.StartConnection)
            ACTION_DISCONNECT -> context.appGraph.gatewayStore.accept(GatewayStore.Intent.StopConnection)
        }
    }
}
