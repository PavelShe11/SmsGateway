package io.github.pavelshe11.mobile_kmp.data

import android.content.ContentValues
import android.content.Context
import android.provider.Telephony
import android.telephony.SubscriptionManager
import android.util.Log
import dev.zacsweers.metro.Inject

@Inject
class SystemInboxWriter(
    private val context: Context,
    private val permissionChecker: SmsPermissionChecker,
) {

    companion object {
        private const val TAG = "SystemInboxWriter"
    }

    fun writeIfDefault(phoneNumber: String, message: String, simSlot: Int?) {
        if (!permissionChecker.isDefaultSmsApp()) return
        runCatching {
            val subId = resolveSubscriptionId(simSlot)
            val values = ContentValues().apply {
                put(Telephony.Sms.ADDRESS, phoneNumber)
                put(Telephony.Sms.BODY, message)
                val now = System.currentTimeMillis()
                put(Telephony.Sms.DATE, now)
                put(Telephony.Sms.DATE_SENT, now)
                put(Telephony.Sms.READ, 0)
                put(Telephony.Sms.SEEN, 0)
                if (subId != null) put(Telephony.Sms.SUBSCRIPTION_ID, subId)
            }
            context.contentResolver.insert(Telephony.Sms.Inbox.CONTENT_URI, values)
            Log.d(TAG, "Wrote incoming SMS from $phoneNumber to system inbox")
        }.onFailure {
            Log.e(TAG, "Failed to write SMS to system inbox", it)
        }
    }

    private fun resolveSubscriptionId(simSlot: Int?): Int? {
        if (simSlot == null) return null
        return try {
            val sm = context.getSystemService(SubscriptionManager::class.java) ?: return null
            sm.activeSubscriptionInfoList?.firstOrNull { it.simSlotIndex == simSlot }?.subscriptionId
        } catch (_: SecurityException) {
            null
        }
    }
}
