package io.github.pavelshe11.smsagent.receiver

import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.util.Log
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.data.SmsBroadcastContract
import io.github.pavelshe11.smsagent.data.SmsStatus
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

class SmsDeliveredReceiver : BroadcastReceiver() {

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onReceive(context: Context, intent: Intent) {
        val statusAt = System.currentTimeMillis()
        val receivedResultCode = resultCode
        val ok = receivedResultCode == Activity.RESULT_OK
        val smsId = intent.getStringExtra(SmsBroadcastContract.EXTRA_SMS_ID) ?: return
        val requestedSlot = intent.getIntExtra(SmsBroadcastContract.EXTRA_TO_SIM, -1)
        val userId = intent.getStringExtra(SmsBroadcastContract.EXTRA_USER_ID) ?: return
        val phone = intent.getStringExtra(SmsBroadcastContract.EXTRA_PHONE).orEmpty()

        val pending = goAsync()
        scope.launch {
            try {
                val slot = SmsBroadcastContract.resolveActualSlot(context, requestedSlot)
                val appGraph = context.appGraph
                appGraph.smsRepository.updateStatus(
                    userId,
                    smsId,
                    if (ok) SmsStatus.DELIVERED else SmsStatus.DELIVERY_ERROR,
                    if (ok) null else context.getString(R.string.sms_result_code, receivedResultCode.toString()),
                    slot,
                    statusAt = statusAt,
                    phone = phone,
                )
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                Log.e("SmsDeliveredReceiver", "Failed to save SMS result for $smsId: ${error.javaClass.simpleName}")
            } finally {
                pending.finish()
            }
        }
    }
}
