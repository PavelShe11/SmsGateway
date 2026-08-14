package io.github.pavelshe11.mobile_kmp.data

import android.content.Context
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.mobile_kmp.di.AppGraph
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.io.File

@Inject
@SingleIn(AppGraph::class)
class SmsQueueStorage(
    private val context: Context,
) {

    private val mutex = Mutex()
    private val instances = mutableMapOf<String, SmsQueue>()

    // Источник истины — диск, а не кэш инстансов: после рестарта приложения кэш пуст,
    // и недренированные аккаунты иначе не находятся.
    val accountIds: Set<String>
        get() = context.filesDir.list().orEmpty()
            .filter { it.startsWith(QUEUE_PREFIX) && it.endsWith(SUFFIX) }
            .mapTo(mutableSetOf()) { it.removeSurrounding(QUEUE_PREFIX, SUFFIX) }

    internal fun file(userId: String): File = File(context.filesDir, "$QUEUE_PREFIX$userId$SUFFIX")

    suspend fun forAccount(userId: String): SmsQueue = mutex.withLock {
        instances.getOrPut(userId) { SmsQueue.open(file(userId)) }
    }
    
    suspend fun forget(userId: String) {
        mutex.withLock { instances.remove(userId) }?.close()
        file(userId).delete()
    }

    companion object {
        private const val QUEUE_PREFIX = "sms_queue_"
        private const val SUFFIX = ".json"
    }
}
