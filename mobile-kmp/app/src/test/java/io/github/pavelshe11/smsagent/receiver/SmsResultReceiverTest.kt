package io.github.pavelshe11.smsagent.receiver

import android.app.Activity
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.appGraph
import io.github.pavelshe11.smsagent.data.SmsBroadcastContract
import io.github.pavelshe11.smsagent.data.SmsStatus
import io.github.pavelshe11.smsagent.di.AppGraph
import io.mockk.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.After
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class SmsResultReceiverTest {
    private val context = mockk<Context>()
    private val graph = mockk<AppGraph>(relaxed = true)
    private val intent = mockk<Intent>()
    private val pending = mockk<BroadcastReceiver.PendingResult>(relaxed = true)

    private fun prepare() {
        mockkStatic("io.github.pavelshe11.smsagent.SmsAgentAppKt")
        every { context.appGraph } returns graph
        every { intent.getStringExtra(SmsBroadcastContract.EXTRA_SMS_ID) } returns "sms"
        every { intent.getStringExtra(SmsBroadcastContract.EXTRA_USER_ID) } returns "user"
        every { intent.getStringExtra(SmsBroadcastContract.EXTRA_PHONE) } returns "phone"
        every { intent.getIntExtra(SmsBroadcastContract.EXTRA_TO_SIM, -1) } returns 1
        every { context.getString(R.string.sms_result_code, *anyVararg()) } answers { "result:${(secondArg<Array<Any>>())[0]}" }
    }

    @After fun tearDown() = unmockkAll()

    @Test fun `both receivers hold broadcast until status is saved`() = runTest {
        prepare()
        for (delivered in listOf(false, true)) {
            val saved = CompletableDeferred<Unit>()
            coEvery { graph.smsRepository.updateStatus(any(), any(), any(), any(), any(), any(), any()) } coAnswers { saved.await() }
            mockkStatic(Dispatchers::class)
            every { Dispatchers.IO } returns StandardTestDispatcher(testScheduler)
            val receiver = spyk<BroadcastReceiver>(if (delivered) SmsDeliveredReceiver() else SmsSentReceiver())
            unmockkStatic(Dispatchers::class)
            every { receiver.resultCode } returns Activity.RESULT_OK
            every { receiver.goAsync() } returns pending
            receiver.onReceive(context, intent)
            runCurrent()
            verify(exactly = 0) { pending.finish() }
            saved.complete(Unit)
            runCurrent()
            verify(exactly = 1) { pending.finish() }
            coVerify { graph.smsRepository.updateStatus("user", "sms", if (delivered) SmsStatus.DELIVERED else SmsStatus.SENT, null, 1, if (delivered) "phone" else "", any()) }
            clearMocks(pending, answers = false)
        }
    }

    @Test fun `both receivers finish broadcast when saving fails`() = runTest {
        prepare()
        coEvery { graph.smsRepository.updateStatus(any(), any(), any(), any(), any(), any(), any()) } throws IllegalStateException("disk")
        for (delivered in listOf(false, true)) {
            mockkStatic(Dispatchers::class)
            every { Dispatchers.IO } returns StandardTestDispatcher(testScheduler)
            val receiver = spyk<BroadcastReceiver>(if (delivered) SmsDeliveredReceiver() else SmsSentReceiver())
            unmockkStatic(Dispatchers::class)
            every { receiver.resultCode } returns Activity.RESULT_OK
            every { receiver.goAsync() } returns pending
            receiver.onReceive(context, intent)
            runCurrent()
            verify(exactly = 1) { pending.finish() }
            clearMocks(pending, answers = false)
        }
    }

    @Test fun `both receivers finish broadcast when processing is cancelled`() = runTest {
        prepare()
        coEvery { graph.smsRepository.updateStatus(any(), any(), any(), any(), any(), any(), any()) } throws CancellationException("cancelled")
        for (delivered in listOf(false, true)) {
            mockkStatic(Dispatchers::class)
            every { Dispatchers.IO } returns StandardTestDispatcher(testScheduler)
            val receiver = spyk<BroadcastReceiver>(if (delivered) SmsDeliveredReceiver() else SmsSentReceiver())
            unmockkStatic(Dispatchers::class)
            every { receiver.resultCode } returns Activity.RESULT_OK
            every { receiver.goAsync() } returns pending
            receiver.onReceive(context, intent)
            runCurrent()
            verify(exactly = 1) { pending.finish() }
            clearMocks(pending, answers = false)
        }
    }

    @Test fun `both receivers finish broadcast when slot resolution fails`() = runTest {
        prepare()
        mockkObject(SmsBroadcastContract)
        every { SmsBroadcastContract.resolveActualSlot(context, 1) } throws IllegalStateException("slot")
        for (delivered in listOf(false, true)) {
            mockkStatic(Dispatchers::class)
            every { Dispatchers.IO } returns StandardTestDispatcher(testScheduler)
            val receiver = spyk<BroadcastReceiver>(if (delivered) SmsDeliveredReceiver() else SmsSentReceiver())
            unmockkStatic(Dispatchers::class)
            every { receiver.resultCode } returns Activity.RESULT_OK
            every { receiver.goAsync() } returns pending
            receiver.onReceive(context, intent)
            runCurrent()
            verify(exactly = 1) { pending.finish() }
            clearMocks(pending, answers = false)
        }
    }

    @Test fun `both receivers capture error code before returning`() = runTest {
        prepare()
        for (delivered in listOf(false, true)) {
            mockkStatic(Dispatchers::class)
            every { Dispatchers.IO } returns StandardTestDispatcher(testScheduler)
            val receiver = spyk<BroadcastReceiver>(if (delivered) SmsDeliveredReceiver() else SmsSentReceiver())
            unmockkStatic(Dispatchers::class)
            var code = 7
            every { receiver.resultCode } answers { code }
            every { receiver.goAsync() } returns pending
            receiver.onReceive(context, intent)
            code = 99
            runCurrent()
            coVerify { graph.smsRepository.updateStatus("user", "sms", if (delivered) SmsStatus.DELIVERY_ERROR else SmsStatus.SEND_ERROR, "result:7", 1, if (delivered) "phone" else "", any()) }
            verify(exactly = 1) { pending.finish() }
            clearMocks(pending, answers = false)
        }
    }

    @Test fun `invalid extras never start asynchronous processing`() {
        prepare()
        every { intent.getStringExtra(SmsBroadcastContract.EXTRA_USER_ID) } returns null
        for (receiver in listOf(spyk(SmsSentReceiver()), spyk(SmsDeliveredReceiver()))) {
            receiver.onReceive(context, intent)
            verify(exactly = 0) { receiver.goAsync() }
        }
        verify(exactly = 0) { context.appGraph }
    }
}
