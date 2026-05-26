package io.github.pavelshe11.mobile_kmp.data

import android.app.Activity
import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.Build
import android.telephony.SmsManager
import android.telephony.SubscriptionManager
import android.util.Log
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.mobile_kmp.di.AppGraph
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

@Inject
@SingleIn(AppGraph::class)
class SmsSender(
    private val context: Context,
    private val smsRepository: SmsRepository,
) {
    companion object {
        private const val TAG = "SmsSender"
        private const val ACTION_SENT = "io.github.pavelshe11.SMS_SENT"
        private const val ACTION_DELIVERED = "io.github.pavelshe11.SMS_DELIVERED"
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    private val _activeSendsCount = MutableStateFlow(0)
    val activeSendsCount: StateFlow<Int> = _activeSendsCount.asStateFlow()

    fun send(task: SendSmsTask) {
        scope.launch {
            _activeSendsCount.update { it + 1 }
            smsRepository.reportSmsStatus(task.smsId, "processing")

            val sentAction = "$ACTION_SENT.${task.smsId}"
            val deliveredAction = "$ACTION_DELIVERED.${task.smsId}"

            val sentReceiver = object : BroadcastReceiver() {
                override fun onReceive(ctx: Context, intent: Intent) {
                    ctx.unregisterReceiver(this)
                    val ok = resultCode == Activity.RESULT_OK
                    val slot = resolveActualSlot(task.toSim)
                    _activeSendsCount.update { count: Int -> (count - 1).coerceAtLeast(0) }
                    scope.launch {
                        smsRepository.reportSmsStatus(
                            task.smsId,
                            if (ok) "sent" else "send_error",
                            if (ok) null else "Result code: $resultCode",
                            slot,
                        )
                    }
                }
            }

            val deliveredReceiver = object : BroadcastReceiver() {
                override fun onReceive(ctx: Context, intent: Intent) {
                    ctx.unregisterReceiver(this)
                    val ok = resultCode == Activity.RESULT_OK
                    val slot = resolveActualSlot(task.toSim)
                    scope.launch {
                        smsRepository.reportSmsStatus(
                            task.smsId,
                            if (ok) "delivered" else "delivery_error",
                            if (ok) null else "Result code: $resultCode",
                            slot,
                        )
                    }
                }
            }

            val flags = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_ONE_SHOT
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
                context.registerReceiver(sentReceiver, IntentFilter(sentAction), Context.RECEIVER_NOT_EXPORTED)
                context.registerReceiver(deliveredReceiver, IntentFilter(deliveredAction), Context.RECEIVER_NOT_EXPORTED)
            } else {
                @Suppress("UnspecifiedRegisterReceiverFlag")
                context.registerReceiver(sentReceiver, IntentFilter(sentAction))
                @Suppress("UnspecifiedRegisterReceiverFlag")
                context.registerReceiver(deliveredReceiver, IntentFilter(deliveredAction))
            }

            val sentIntent = PendingIntent.getBroadcast(
                context, task.smsId.hashCode(), Intent(sentAction).setPackage(context.packageName), flags
            )
            val deliveredIntent = PendingIntent.getBroadcast(
                context, task.smsId.hashCode() + 1, Intent(deliveredAction).setPackage(context.packageName), flags
            )

            runCatching {
                resolveSmsManager(task.toSim).sendTextMessage(
                    task.phoneNumber, null, task.message, sentIntent, deliveredIntent
                )
            }.onFailure { e ->
                Log.e(TAG, "sendTextMessage failed for smsId=${task.smsId}", e)
                context.unregisterReceiver(sentReceiver)
                context.unregisterReceiver(deliveredReceiver)
                smsRepository.reportSmsStatus(task.smsId, "send_error", e.message, resolveActualSlot(task.toSim))
                _activeSendsCount.update { (it - 1).coerceAtLeast(0) }
            }
        }
    }

    private fun resolveActualSlot(toSim: Int): Int? {
        if (toSim >= 0) return toSim
        return try {
            val sm = context.getSystemService(SubscriptionManager::class.java) ?: return null
            val defaultSubId = SubscriptionManager.getDefaultSmsSubscriptionId()
            sm.activeSubscriptionInfoList?.firstOrNull { it.subscriptionId == defaultSubId }?.simSlotIndex
        } catch (_: SecurityException) {
            null
        }
    }

    private fun resolveSmsManager(toSim: Int): SmsManager {
        val default = context.getSystemService(SmsManager::class.java)!!
        if (toSim < 0) return default
        return try {
            val sm = context.getSystemService(SubscriptionManager::class.java) ?: return default
            val sub = sm.activeSubscriptionInfoList?.firstOrNull { it.simSlotIndex == toSim }
                ?: return default
            default.createForSubscriptionId(sub.subscriptionId)
        } catch (_: SecurityException) {
            default
        }
    }
}
