package io.github.pavelshe11.mobile_kmp.receiver

import android.app.role.RoleManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.os.Build
import android.provider.Telephony
import android.telephony.SubscriptionManager
import android.util.Log
import io.github.pavelshe11.mobile_kmp.appGraph
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

class IncomingSmsReceiver : BroadcastReceiver() {

    companion object {
        private const val TAG = "IncomingSmsReceiver"
    }

    private fun resolveSimSlot(context: Context, intent: Intent): Int? {
        val subId = intent.getIntExtra(SubscriptionManager.EXTRA_SUBSCRIPTION_INDEX, -1)
        if (subId == -1) return null
        return try {
            val sm = context.getSystemService(SubscriptionManager::class.java) ?: return null
            sm.activeSubscriptionInfoList?.firstOrNull { it.subscriptionId == subId }?.simSlotIndex
        } catch (_: SecurityException) {
            null
        }
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onReceive(ctx: Context, intent: Intent) {
        if (intent.action != Telephony.Sms.Intents.SMS_RECEIVED_ACTION &&
            intent.action != Telephony.Sms.Intents.SMS_DELIVER_ACTION) return

        val isDefault = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            ctx.getSystemService(RoleManager::class.java).isRoleHeld(RoleManager.ROLE_SMS)
        } else {
            Telephony.Sms.getDefaultSmsPackage(ctx) == ctx.packageName
        }

        if (intent.action == Telephony.Sms.Intents.SMS_RECEIVED_ACTION && isDefault) return

        val messages = Telephony.Sms.Intents.getMessagesFromIntent(intent)
        if (messages.isNullOrEmpty()) return

        val sender = messages.first().displayOriginatingAddress ?: return
        val body = messages.joinToString("") { it.messageBody }
        val simSlot = resolveSimSlot(ctx, intent)

        val smsRepository = ctx.appGraph.smsRepository

        scope.launch {
            smsRepository.saveIncomingSms(phoneNumber = sender, message = body, simSlot = simSlot)
            Log.d(TAG, "Incoming SMS from $sender processed (slot=$simSlot)")
        }
    }
}
