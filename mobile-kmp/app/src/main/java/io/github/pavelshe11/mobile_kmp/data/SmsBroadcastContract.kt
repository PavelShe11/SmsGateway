package io.github.pavelshe11.mobile_kmp.data

import android.content.Context
import android.os.Build
import android.telephony.SubscriptionManager

internal object SmsBroadcastContract {
    const val ACTION_SENT = "io.github.pavelshe11.SMS_SENT"
    const val ACTION_DELIVERED = "io.github.pavelshe11.SMS_DELIVERED"
    const val EXTRA_SMS_ID = "sms_id"
    const val EXTRA_PHONE = "phone"
    const val EXTRA_TEXT = "text"
    const val EXTRA_TO_SIM = "to_sim"
    const val EXTRA_USER_ID = "user_id"

    fun resolveActualSlot(context: Context, toSim: Int): Int? {
        if (toSim >= 0) return toSim
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.N) return null
        return try {
            val sm = context.getSystemService(SubscriptionManager::class.java) ?: return null
            val defaultSubId = SubscriptionManager.getDefaultSmsSubscriptionId()
            sm.activeSubscriptionInfoList?.firstOrNull { it.subscriptionId == defaultSubId }?.simSlotIndex
        } catch (_: SecurityException) {
            null
        }
    }
}
