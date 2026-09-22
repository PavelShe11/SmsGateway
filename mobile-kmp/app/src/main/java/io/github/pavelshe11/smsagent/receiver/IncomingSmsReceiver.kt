package io.github.pavelshe11.smsagent.receiver

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.provider.Telephony
import android.telephony.SubscriptionManager
import android.util.Log
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.data.DeviceInfo
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch

class IncomingSmsReceiver : BroadcastReceiver() {

    companion object {
        private const val TAG = "IncomingSmsReceiver"
        private const val EXTRA_SUBSCRIPTION_LEGACY = "subscription"
    }

    private fun resolveSimInfo(context: Context, intent: Intent): DeviceInfo.SimInfo? {
        val subId = intent.getIntExtra(SubscriptionManager.EXTRA_SUBSCRIPTION_INDEX, -1)
            .takeIf { it != -1 }
            ?: intent.getIntExtra(EXTRA_SUBSCRIPTION_LEGACY, -1)
        if (subId == -1) return null
        return context.appGraph.deviceInfo.getSimInfoBySubscriptionId(subId)
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onReceive(ctx: Context, intent: Intent) {
        if (intent.action != Telephony.Sms.Intents.SMS_RECEIVED_ACTION &&
            intent.action != Telephony.Sms.Intents.SMS_DELIVER_ACTION) return

        if (intent.action == Telephony.Sms.Intents.SMS_RECEIVED_ACTION && ctx.appGraph.smsPermissionChecker.isDefaultSmsApp()) return

        val messages = Telephony.Sms.Intents.getMessagesFromIntent(intent)
        if (messages.isNullOrEmpty()) return

        val sender = messages.first().displayOriginatingAddress ?: return
        val body = messages.joinToString("") { it.messageBody }

        val appGraph = ctx.appGraph

        // goAsync: без него onReceive возвращает управление сразу, Android считает приём
        // законченным, и процесс уходит в cached — корутину ниже замораживают/убивают, не
        // дождавшись записи в очередь. С SMS_DELIVER (приложение по умолчанию) это маскируется
        // временным послаблением для дефолтного SMS-приложения, с SMS_RECEIVED — нет.
        // resolveSimInfo/writeIfDefault тоже здесь, а не в onReceive: это IPC
        // (SubscriptionManager, ContentResolver.insert) на главном потоке ловил ANR
        // под нагрузкой на system_server.
        val pending = goAsync()
        scope.launch {
            val userId = try {
                val simInfo = resolveSimInfo(ctx, intent)
                appGraph.systemInboxWriter.writeIfDefault(sender, body, simInfo?.slot)
                appGraph.storage.activeUserId.first()?.also { userId ->
                    appGraph.smsRepository.saveIncomingSms(userId, correspondentPhoneNumber = sender, message = body, simInfo = simInfo)
                    Log.d(TAG, "Incoming SMS from $sender saved (slot=${simInfo?.slot})")
                }
            } finally {
                // Отпускаем broadcast сразу, как SMS легла на диск: у него FLAG_RECEIVER_FOREGROUND,
                // то есть всего 10 с, а сеть ниже при недоступном сервере тратит их одним connect.
                pending.finish()
            }
            // Досылка уже вне broadcast — её таймауты никому не мешают. Не дошло (процесс
            // заморозили/убили) — уедет на ConnectionEstablished из очереди на диске.
            if (userId != null) runCatching { appGraph.smsRepository.syncAll(userId) }
        }
    }
}
