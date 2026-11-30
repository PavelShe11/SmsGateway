package io.github.pavelshe11.smsagent.data

import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.os.Build
import android.telephony.SmsManager
import android.telephony.SubscriptionManager
import android.util.Log
import androidx.core.net.toUri
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.smsagent.di.AppGraph
import io.github.pavelshe11.smsagent.receiver.SmsDeliveredReceiver
import io.github.pavelshe11.smsagent.receiver.SmsSentReceiver
import io.github.pavelshe11.smsagent.repository.SmsRepository
import kotlinx.coroutines.CancellationException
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
        scope.launch { sendTask(task, userId) }
    }

    // The suspending boundary lets tests hold Android submission while the real queue syncs.
    internal suspend fun sendTask(
        task: SendSmsTask,
        userId: String,
        submit: suspend () -> Unit = { submitToAndroid(task, userId) },
    ) {
        if (!smsRepository.enqueue(userId, task.smsId, task.correspondentPhoneNumber, task.message)) {
            Log.i(TAG, "duplicate task:send_sms for smsId=${task.smsId}, eligible status will be re-sent")
            return
        }
        try {
            submit()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Log.e(TAG, "SMS submission failed for smsId=${task.smsId}: ${e.javaClass.simpleName}")
            val slot = try {
                SmsBroadcastContract.resolveActualSlot(context, task.toSim)
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                // SIM metadata must not prevent persisting the actual submission failure.
                null
            }
            smsRepository.updateStatus(
                userId,
                task.smsId,
                SmsStatus.SEND_ERROR,
                e.message,
                slot,
            )
            return
        }
        try {
            smsRepository.markSubmitted(userId, task.smsId)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            // Android accepted the request: a disk failure cannot establish SEND_ERROR.
            Log.e(TAG, "Could not persist SMS submission for smsId=${task.smsId}: ${e.javaClass.simpleName}")
        }
    }

    private fun submitToAndroid(task: SendSmsTask, userId: String) {
        val flags = PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_ONE_SHOT
        val taskExtras: Intent.() -> Unit = {
            putExtra(SmsBroadcastContract.EXTRA_SMS_ID, task.smsId)
            putExtra(SmsBroadcastContract.EXTRA_TO_SIM, task.toSim)
            putExtra(SmsBroadcastContract.EXTRA_USER_ID, userId)
            // Телефон — для экрана очереди у записи, воссозданной поздним delivered (§17).
            // Тело не кладём: оно тяжелее, а extras не сработавшего delivered живут в системе.
            putExtra(SmsBroadcastContract.EXTRA_PHONE, task.correspondentPhoneNumber)
        }
        // Уникальность PendingIntent'ов держится на data-Uri, а не на requestCode:
        // filterEquals игнорирует extras, но сравнивает data, поэтому разные sms_id дают
        // заведомо разные интенты. Прежняя схема (smsId.hashCode() и +1) не инъективна —
        // при совпадении getBroadcast вернул бы существующий PendingIntent с чужим
        // sms_id, и отчёт уехал бы не по той SMS. Ресивер адресуется классом: манифестный
        // intent-filter объявлен без <data> и интент с Uri через него не прошёл бы.
        fun reportIntent(cls: Class<*>, action: String) =
            Intent(context, cls)
                .setAction(action)
                .setData(SmsBroadcastContract.reportUri(action, task.smsId).toUri())
                .apply(taskExtras)

        val sentIntent = PendingIntent.getBroadcast(
            context, 0,
            reportIntent(SmsSentReceiver::class.java, SmsBroadcastContract.ACTION_SENT),
            flags
        )
        val deliveredIntent = PendingIntent.getBroadcast(
            context, 0,
            reportIntent(SmsDeliveredReceiver::class.java, SmsBroadcastContract.ACTION_DELIVERED),
            flags
        )

        resolveSmsManager(task.toSim).sendTextMessage(
            task.correspondentPhoneNumber,
            null,
            task.message,
            sentIntent,
            deliveredIntent,
        )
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
