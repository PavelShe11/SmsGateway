package io.github.pavelshe11.smsagent.data

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.core.DataStoreFactory
import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.smsagent.di.AppGraph
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import java.io.File

@Inject
@SingleIn(AppGraph::class)
class AccountSettingsStorage(private val context: Context) {

    private val mutex = Mutex()
    private val instances = mutableMapOf<String, Entry>()

    private class Entry(val scope: CoroutineScope, val dataStore: DataStore<AccountSettings>)

    internal fun file(userId: String): File = File(context.filesDir, "$SETTINGS_PREFIX$userId.json")

    // Партиционирование по аккаунтам: свой DataStore-файл на каждый userId (AccountFiles),
    // один инстанс DataStore на файл — иначе DataStore ломается при двух инстансах на один файл.
    // Скоуп храним сами: DataStore считает файл "занятым", пока его внутренний скоуп жив,
    // поэтому при forget() его нужно явно отменить перед удалением файла.
    suspend fun forAccount(userId: String): DataStore<AccountSettings> = mutex.withLock {
        instances.getOrPut(userId) {
            val scope = CoroutineScope(SupervisorJob())
            Entry(scope, DataStoreFactory.create(serializer = AccountSettingsSerializer, scope = scope) { file(userId) })
        }.dataStore
    }

    /** Файл на месте — аккаунт ещё жив (активный или дренируется); нет — он уже забыт. */
    fun exists(userId: String): Boolean = file(userId).exists()

    suspend fun forget(userId: String) {
        mutex.withLock { instances.remove(userId)?.scope?.cancel() }
        file(userId).delete()
    }

    companion object {
        private const val SETTINGS_PREFIX = "device_settings_"
    }
}
