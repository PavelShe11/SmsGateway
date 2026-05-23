package io.github.pavelshe11.mobile_kmp.data

import android.content.Context
import android.os.BatteryManager
import android.telephony.SubscriptionManager
import dev.zacsweers.metro.Inject
import io.github.pavelshe11.mobile_kmp.BuildConfig

@Inject
class DeviceInfo(private val context: Context) {

    data class SimInfo(
        val slot: Int,
        val operator: String
    )

    fun getBatteryLevel(): Int {
        val bm = context.getSystemService(Context.BATTERY_SERVICE) as BatteryManager
        return bm.getIntProperty(BatteryManager.BATTERY_PROPERTY_CAPACITY).coerceIn(0, 100)
    }

    fun isCharging(): Boolean {
        val bm = context.getSystemService(Context.BATTERY_SERVICE) as BatteryManager
        val status = bm.getIntProperty(BatteryManager.BATTERY_PROPERTY_STATUS)
        return status == BatteryManager.BATTERY_STATUS_CHARGING
    }

    fun getSimList(): List<SimInfo> {
        val sm = context.getSystemService(Context.TELEPHONY_SUBSCRIPTION_SERVICE) as SubscriptionManager
        return try {
            sm.activeSubscriptionInfoList.orEmpty().map { info ->
                SimInfo(
                    info.simSlotIndex,
                    info.carrierName?.toString() ?: "Unknown"
                )
            }
        } catch (_: SecurityException) {
            emptyList()
        }
    }

    fun getAppVersion(): String = BuildConfig.VERSION_NAME

    fun getAndroidVersion(): String = android.os.Build.VERSION.RELEASE

}