package io.github.pavelshe11.mobile_kmp.receiver

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.provider.Telephony
import android.util.Log
import io.github.pavelshe11.mobile_kmp.appGraph
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

class IncomingSmsReceiver : BroadcastReceiver() {

    companion object {
        private const val TAG = "IncomingSmsReceiver"
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Telephony.Sms.Intents.SMS_RECEIVED_ACTION) return

        val messages = Telephony.Sms.Intents.getMessagesFromIntent(intent)
        if (messages.isNullOrEmpty()) return

        val sender = messages.first().displayOriginatingAddress ?: return
        val body = messages.joinToString("") { it.messageBody }

        val graph = context.appGraph
        val apiClient = graph.gatewayApiClient
        val storage = graph.storage

        scope.launch {
            val apiUrl = storage.serverUrl.first() ?: return@launch
            val token = storage.deviceToken.first() ?: return@launch
            val deviceId = storage.deviceId.first() ?: return@launch

            apiClient.receiveSms(
                apiUrl = apiUrl,
                deviceToken = token,
                deviceId = deviceId,
                phoneNumber = sender,
                message = body,
            ).onFailure { Log.e(TAG, "Failed to report incoming SMS from $sender", it) }
        }
    }
}
