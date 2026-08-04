package io.github.pavelshe11.mobile_kmp.data

import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.BatteryManager
import android.os.Build
import android.provider.Settings
import android.telephony.SubscriptionInfo
import android.telephony.SubscriptionManager
import dev.zacsweers.metro.Inject
import io.github.pavelshe11.mobile_kmp.BuildConfig

@Inject
class DeviceInfo(private val context: Context) {

    data class SimInfo(
        val slot: Int,
        val operator: String,
        val carrierId: Int?,
        val phoneNumber: String,
    )

    fun getBatteryLevel(): Int {
        val bm = context.getSystemService(Context.BATTERY_SERVICE) as BatteryManager
        return bm.getIntProperty(BatteryManager.BATTERY_PROPERTY_CAPACITY).coerceIn(0, 100)
    }

    fun isCharging(): Boolean {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val bm = context.getSystemService(Context.BATTERY_SERVICE) as BatteryManager
            return bm.getIntProperty(BatteryManager.BATTERY_PROPERTY_STATUS) == BatteryManager.BATTERY_STATUS_CHARGING
        }
        val battery = context.registerReceiver(null, IntentFilter(Intent.ACTION_BATTERY_CHANGED))
        val status = battery?.getIntExtra(BatteryManager.EXTRA_STATUS, -1) ?: -1
        return status == BatteryManager.BATTERY_STATUS_CHARGING
    }

    fun getSimList(): List<SimInfo> {
        val sm = context.getSystemService(Context.TELEPHONY_SUBSCRIPTION_SERVICE) as SubscriptionManager
        return try {
            sm.activeSubscriptionInfoList.orEmpty().map { toSimInfo(sm, it) }
        } catch (_: SecurityException) {
            emptyList()
        }
    }

    fun getSimInfoBySubscriptionId(subscriptionId: Int): SimInfo? {
        val sm = context.getSystemService(Context.TELEPHONY_SUBSCRIPTION_SERVICE) as SubscriptionManager
        return try {
            sm.activeSubscriptionInfoList?.firstOrNull { it.subscriptionId == subscriptionId }?.let { toSimInfo(sm, it) }
        } catch (_: SecurityException) {
            null
        }
    }

    private fun toSimInfo(sm: SubscriptionManager, info: SubscriptionInfo): SimInfo = SimInfo(
        info.simSlotIndex,
        info.carrierName?.toString() ?: "Unknown",
        getCarrierId(info),
        getPhoneNumber(sm, info.subscriptionId),
    )

    private fun getCarrierId(info: SubscriptionInfo): Int? =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) info.carrierId else null

    private fun getPhoneNumber(sm: SubscriptionManager, subscriptionId: Int): String = try {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            sm.getPhoneNumber(subscriptionId)
        } else {
            @Suppress("DEPRECATION")
            sm.getActiveSubscriptionInfo(subscriptionId)?.number ?: ""
        }
    } catch (_: SecurityException) {
        ""
    }

    fun getAppVersion(): String = BuildConfig.VERSION_NAME

    fun getAndroidVersion(): String = Build.VERSION.RELEASE

    @SuppressLint("HardwareIds")
    fun getAndroidId(): String =
        Settings.Secure.getString(context.contentResolver, Settings.Secure.ANDROID_ID) ?: ""

}
