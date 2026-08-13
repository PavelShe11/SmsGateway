package io.github.pavelshe11.mobile_kmp.data

import androidx.datastore.core.DataStore
import androidx.datastore.core.DataStoreFactory
import androidx.datastore.core.Serializer
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.job
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.io.File
import java.io.InputStream
import java.io.OutputStream

@Serializable
data class PendingSmsStatus(
    val smsId: String,
    val phone: String,
    val text: String,
    val status: SmsStatus,
    val createdAt: Long = System.currentTimeMillis(),
    val error: String? = null,
)

@Serializable
data class PendingIncomingSms(
    val correspondentPhoneNumber: String,
    val message: String,
    val sim: GatewayWsClient.SimInfo? = null,
)

@Serializable
private data class QueueFile(
    val outgoing: List<PendingSmsStatus> = emptyList(),
    val incoming: List<PendingIncomingSms> = emptyList(),
)

private object QueueFileSerializer : Serializer<QueueFile> {
    private val json = Json { ignoreUnknownKeys = true }

    override val defaultValue = QueueFile()

    override suspend fun readFrom(input: InputStream): QueueFile =
        runCatching { json.decodeFromString(QueueFile.serializer(), input.readBytes().decodeToString()) }
            .getOrDefault(defaultValue)

    override suspend fun writeTo(t: QueueFile, output: OutputStream) {
        withContext(Dispatchers.IO) {
            output.write(json.encodeToString(QueueFile.serializer(), t).encodeToByteArray())
        }
    }
}

// Простое хранилище: только сырые outgoing/incoming и их редактирование.
// Что из этого considered "активным"/видимым — решает SmsRepository, не стор.
class SmsQueue private constructor(
    private val store: DataStore<QueueFile>,
    private val scope: CoroutineScope,
) {
    val outgoing: Flow<List<PendingSmsStatus>> = store.data.map { it.outgoing }
    val incoming: Flow<List<PendingIncomingSms>> = store.data.map { it.incoming }

    companion object {
        private const val MAX_OUTGOING = 50

        fun open(file: File): SmsQueue {
            val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
            val store = DataStoreFactory.create(serializer = QueueFileSerializer, scope = scope) { file }
            return SmsQueue(store, scope)
        }
    }

    suspend fun close() {
        scope.coroutineContext.job.cancelAndJoin()
    }

    suspend fun isEmpty(): Boolean = store.data.first().let { it.outgoing.isEmpty() && it.incoming.isEmpty() }

    /** @return true — запись добавлена; false — smsId уже в очереди (повторная выдача задачи). */
    suspend fun add(smsId: String, phone: String, text: String): Boolean {
        var added = false
        store.updateData { q ->
            added = false
            if (q.outgoing.any { it.smsId == smsId }) return@updateData q
            added = true
            val list = listOf(PendingSmsStatus(smsId, phone, text, SmsStatus.PROCESSING)) + q.outgoing
            q.copy(outgoing = list.take(MAX_OUTGOING))
        }
        return added
    }

    suspend fun updateStatus(smsId: String, status: SmsStatus, error: String?) {
        store.updateData { q ->
            val idx = q.outgoing.indexOfFirst { it.smsId == smsId }
            if (idx < 0) return@updateData q
            val list = q.outgoing.toMutableList()
            list[idx] = list[idx].copy(status = status, error = error)
            q.copy(outgoing = list)
        }
    }

    suspend fun removeOutgoing(smsId: String) {
        store.updateData { q -> q.copy(outgoing = q.outgoing.filterNot { it.smsId == smsId }) }
    }

    suspend fun addIncoming(item: PendingIncomingSms) {
        store.updateData { q -> q.copy(incoming = q.incoming + item) }
    }

    suspend fun replaceIncoming(items: List<PendingIncomingSms>) {
        store.updateData { q -> q.copy(incoming = items) }
    }
}
