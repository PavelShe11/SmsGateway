package io.github.pavelshe11.mobile_kmp.receiver

import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import io.github.pavelshe11.mobile_kmp.appGraph
import io.github.pavelshe11.mobile_kmp.data.SmsBroadcastContract
import io.github.pavelshe11.mobile_kmp.data.SmsStatus
import io.github.pavelshe11.mobile_kmp.store.GatewayIntent
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

class SmsSentReceiver : BroadcastReceiver() {

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onReceive(context: Context, intent: Intent) {
        val ok = resultCode == Activity.RESULT_OK
        val smsId = intent.getStringExtra(SmsBroadcastContract.EXTRA_SMS_ID) ?: return
        val slot = SmsBroadcastContract.resolveActualSlot(context, intent.getIntExtra(SmsBroadcastContract.EXTRA_TO_SIM, -1))
        val userId = intent.getStringExtra(SmsBroadcastContract.EXTRA_USER_ID) ?: return

        scope.launch {
            val appGraph = context.appGraph
            appGraph.smsRepository.updateStatus(
                userId,
                smsId,
                if (ok) SmsStatus.SENT else SmsStatus.SEND_ERROR,
                if (ok) null else "Result code: $resultCode",
                slot,
            )
            if (!ok && !appGraph.smsPermissionChecker.isSmsGranted()) {
                appGraph.gatewayStore.accept(GatewayIntent.StopConnection)
            }
        }
    }

}
