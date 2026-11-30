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
import io.github.pavelshe11.smsagent.store.GatewayIntent
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

class SmsSentReceiver : BroadcastReceiver() {

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onReceive(context: Context, intent: Intent) {
        val statusAt = System.currentTimeMillis()
        val receivedResultCode = resultCode
        val ok = receivedResultCode == Activity.RESULT_OK
        val smsId = intent.getStringExtra(SmsBroadcastContract.EXTRA_SMS_ID) ?: return
        val requestedSlot = intent.getIntExtra(SmsBroadcastContract.EXTRA_TO_SIM, -1)
        val userId = intent.getStringExtra(SmsBroadcastContract.EXTRA_USER_ID) ?: return

        val pending = goAsync()
        scope.launch {
            try {
                val slot = SmsBroadcastContract.resolveActualSlot(context, requestedSlot)
                val appGraph = context.appGraph
                appGraph.smsRepository.updateStatus(
                    userId,
                    smsId,
                    if (ok) SmsStatus.SENT else SmsStatus.SEND_ERROR,
                    if (ok) null else context.getString(R.string.sms_result_code, receivedResultCode.toString()),
                    slot,
                    statusAt = statusAt,
                )
                if (!ok && !appGraph.smsPermissionChecker.isSmsGranted()) {
                    appGraph.gatewayStore.accept(GatewayIntent.StopConnection)
                }
            } catch (error: CancellationException) {
                throw error
            } catch (error: Exception) {
                Log.e("SmsSentReceiver", "Failed to save SMS result for $smsId: ${error.javaClass.simpleName}")
            } finally {
                pending.finish()
            }
        }
    }

}
