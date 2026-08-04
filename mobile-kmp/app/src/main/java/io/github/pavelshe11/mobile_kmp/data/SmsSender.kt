package io.github.pavelshe11.mobile_kmp.data

import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.Build
import android.telephony.SmsManager
import android.telephony.SubscriptionManager
import android.util.Log
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.mobile_kmp.di.AppGraph
import io.github.pavelshe11.mobile_kmp.repository.SmsRepository
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

@Inject
@SingleIn(AppGraph::class)
class SmsSender(
    private val context: Context,
    private val smsRepository: SmsRepository,
) {
    companion object {
        private const val TAG = "SmsSender"
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    fun send(task: SendSmsTask, userId: String) {
        scope.launch {
            launch {
                smsRepository.updateSmsStatus(
                    userId,
                    task.smsId,
                    SmsStatus.PROCESSING,
                    phone = task.phoneNumber,
                    text = task.message
                )
            }

            val flags = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_ONE_SHOT
            val taskExtras: Intent.() -> Unit = {
                putExtra(SmsBroadcastContract.EXTRA_SMS_ID, task.smsId)
                putExtra(SmsBroadcastContract.EXTRA_PHONE, task.phoneNumber)
                putExtra(SmsBroadcastContract.EXTRA_TEXT, task.message)
                putExtra(SmsBroadcastContract.EXTRA_TO_SIM, task.toSim)
                putExtra(SmsBroadcastContract.EXTRA_USER_ID, userId)
            }
            val sentIntent = PendingIntent.getBroadcast(
                context, task.smsId.hashCode(),
                Intent(SmsBroadcastContract.ACTION_SENT)
                    .setPackage(context.packageName)
                    .apply(taskExtras),
                flags
            )
            val deliveredIntent = PendingIntent.getBroadcast(
                context, task.smsId.hashCode() + 1,
                Intent(SmsBroadcastContract.ACTION_DELIVERED)
                    .setPackage(context.packageName)
                    .apply(taskExtras),
                flags
            )

            runCatching {
                resolveSmsManager(task.toSim).sendTextMessage(
                    task.phoneNumber,
                    null,
                    task.message,
                    sentIntent,
                    deliveredIntent
                )
            }.onFailure { e ->
                Log.e(TAG, "sendTextMessage failed for smsId=${task.smsId}", e)
                smsRepository.updateSmsStatus(
                    userId,
                    task.smsId,
                    SmsStatus.SEND_ERROR,
                    e.message,
                    SmsBroadcastContract.resolveActualSlot(context, task.toSim),
                    phone = task.phoneNumber,
                    text = task.message,
                )
            }
        }
    }

    private fun resolveSmsManager(toSim: Int): SmsManager {
        val default = getDefaultSmsManager()
        if (toSim < 0) return default
        return try {
            val sm = context.getSystemService(SubscriptionManager::class.java) ?: return default
            val sub = sm.activeSubscriptionInfoList?.firstOrNull {
                it.simSlotIndex == toSim
            } ?: return default
            getSmsManagerForSubscriptionId(sub.subscriptionId)
        } catch (_: SecurityException) {
            default
        }
    }

    private fun getDefaultSmsManager(): SmsManager =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            context.getSystemService(SmsManager::class.java)!!
        } else {
            SmsManager.getDefault()
        }

    private fun getSmsManagerForSubscriptionId(subId: Int): SmsManager =
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
            context.getSystemService(SmsManager::class.java)!!.createForSubscriptionId(subId)
        } else {
            SmsManager.getSmsManagerForSubscriptionId(subId)
        }
}
