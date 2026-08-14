package io.github.pavelshe11.smsagent.receiver

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.store.GatewayIntent

class NotificationActionReceiver : BroadcastReceiver() {

    companion object {
        const val ACTION_CONNECT    = "io.github.pavelshe11.smsagent.ACTION_CONNECT"
        const val ACTION_DISCONNECT = "io.github.pavelshe11.smsagent.ACTION_DISCONNECT"
    }

    override fun onReceive(context: Context, intent: Intent) {
        when (intent.action) {
            ACTION_CONNECT    -> context.appGraph.gatewayStore.accept(GatewayIntent.StartConnection)
            ACTION_DISCONNECT -> context.appGraph.gatewayStore.accept(GatewayIntent.StopConnection)
        }
    }
}
