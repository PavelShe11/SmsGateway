package io.github.pavelshe11.mobile_kmp.data

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.io.File

@Serializable
data class PendingSmsStatus(
    val smsId: String,
    val status: SmsStatus,
    val error: String? = null,
)

@Serializable
data class PendingIncomingSms(
    val phoneNumber: String,
    val message: String,
    val simSlot: Int? = null,
)

@Serializable
private data class QueueFile(
    val outgoing: List<PendingSmsStatus> = emptyList(),
    val incoming: List<PendingIncomingSms> = emptyList(),
    val activity: List<SmsActivityItem> = emptyList(),
)

class SmsQueue(private val file: File) {

    private val json = Json { ignoreUnknownKeys = true }
    private val mutex = Mutex()

    private val _activity = MutableStateFlow(read().activity)
    val activity: StateFlow<List<SmsActivityItem>> = _activity.asStateFlow()

    suspend fun readOutgoing(): List<PendingSmsStatus> = mutex.withLock { read().outgoing }

    suspend fun readIncoming(): List<PendingIncomingSms> = mutex.withLock { read().incoming }

    suspend fun upsertOutgoing(smsId: String, status: SmsStatus, error: String?) = mutex.withLock {
        val q = read()
        val list = q.outgoing.toMutableList()
        val idx = list.indexOfFirst { it.smsId == smsId }
        val item = PendingSmsStatus(smsId, status, error)
        if (idx >= 0) list[idx] = item else list.add(item)
        write(q.copy(outgoing = list))
    }

    suspend fun removeOutgoing(smsId: String) = mutex.withLock {
        val q = read()
        write(q.copy(outgoing = q.outgoing.filterNot { it.smsId == smsId }))
    }

    suspend fun addIncoming(item: PendingIncomingSms) = mutex.withLock {
        val q = read()
        write(q.copy(incoming = q.incoming + item))
    }

    suspend fun replaceIncoming(items: List<PendingIncomingSms>) = mutex.withLock {
        write(read().copy(incoming = items))
    }

    suspend fun upsertActivity(item: SmsActivityItem) = mutex.withLock {
        val q = read()
        val list = q.activity.toMutableList()
        val idx = list.indexOfFirst { it.id == item.id }
        if (idx >= 0) list[idx] = item else list.add(0, item)
        val trimmed = list.take(50)
        write(q.copy(activity = trimmed))
        _activity.value = trimmed
    }

    private fun read(): QueueFile {
        if (!file.exists() || file.length() == 0L) return QueueFile()
        return runCatching {
            json.decodeFromString<QueueFile>(file.readText())
        }.getOrDefault(QueueFile())
    }

    private fun write(q: QueueFile) {
        file.writeText(json.encodeToString(QueueFile.serializer(), q))
    }
}
