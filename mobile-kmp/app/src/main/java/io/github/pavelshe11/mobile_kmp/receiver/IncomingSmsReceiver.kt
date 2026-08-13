package io.github.pavelshe11.mobile_kmp.receiver

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.provider.Telephony
import android.telephony.SubscriptionManager
import android.util.Log
import io.github.pavelshe11.mobile_kmp.appGraph
import io.github.pavelshe11.mobile_kmp.data.DeviceInfo
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

class IncomingSmsReceiver : BroadcastReceiver() {

    companion object {
        private const val TAG = "IncomingSmsReceiver"
        private const val EXTRA_SUBSCRIPTION_LEGACY = "subscription"
    }

    private fun resolveSimInfo(context: Context, intent: Intent): DeviceInfo.SimInfo? {
        val subId = intent.getIntExtra(SubscriptionManager.EXTRA_SUBSCRIPTION_INDEX, -1)
            .takeIf { it != -1 }
            ?: intent.getIntExtra(EXTRA_SUBSCRIPTION_LEGACY, -1)
        if (subId == -1) return null
        return context.appGraph.deviceInfo.getSimInfoBySubscriptionId(subId)
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onReceive(ctx: Context, intent: Intent) {
        if (intent.action != Telephony.Sms.Intents.SMS_RECEIVED_ACTION &&
            intent.action != Telephony.Sms.Intents.SMS_DELIVER_ACTION) return

        if (intent.action == Telephony.Sms.Intents.SMS_RECEIVED_ACTION && ctx.appGraph.smsPermissionChecker.isDefaultSmsApp()) return

        val messages = Telephony.Sms.Intents.getMessagesFromIntent(intent)
        if (messages.isNullOrEmpty()) return

        val sender = messages.first().displayOriginatingAddress ?: return
        val body = messages.joinToString("") { it.messageBody }
        val simInfo = resolveSimInfo(ctx, intent)

        val appGraph = ctx.appGraph
        appGraph.systemInboxWriter.writeIfDefault(sender, body, simInfo?.slot)

        scope.launch {
            val userId = appGraph.storage.activeUserId.first() ?: return@launch
            appGraph.smsRepository.saveIncomingSms(userId, correspondentPhoneNumber = sender, message = body, simInfo = simInfo)
            Log.d(TAG, "Incoming SMS from $sender processed (slot=${simInfo?.slot})")
        }
    }
}
