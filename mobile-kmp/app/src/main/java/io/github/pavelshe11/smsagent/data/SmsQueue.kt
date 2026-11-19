package io.github.pavelshe11.smsagent.data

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
    /** Пусто у записи-«только отчёт», воссозданной по intent'у без телефона (выпущен до его добавления в extras). */
    val phone: String = "",
    /** Пусто у записи-«только отчёт», воссозданной по позднему callback'у (§17): тело нужно для отправки, а не для отчёта. */
    val text: String = "",
    val status: SmsStatus,
    val createdAt: Long = System.currentTimeMillis(),
    val error: String? = null,
    /** Сервер подтвердил именно текущий [status]. Любая локальная правка статуса сбрасывает флаг. */
    val synced: Boolean = false,
    /** Слот SIM, с которого фактически ушла SMS; нужен при досылке статуса пачкой. */
    val simSlot: Int? = null,
    val statusAt: Long? = null,
    /** Локальная запись ещё не подтверждена возвратом вызова Android или callback'ом. */
    val submissionPending: Boolean = false,
) {
    val readyToSync: Boolean get() = !submissionPending && !synced
}

@Serializable
data class PendingIncomingSms(
    val correspondentPhoneNumber: String,
    val message: String,
    val sim: GatewayWsClient.SimInfo? = null,
    val statusAt: Long? = null,
)

@Serializable
private data class QueueFile(
    val outgoing: List<PendingSmsStatus> = emptyList(),
    val incoming: List<PendingIncomingSms> = emptyList(),
)

private object QueueFileSerializer : Serializer<QueueFile> {
    private val json = Json {
        ignoreUnknownKeys = true
        // createdAt имеет динамический default: его пропуск изменил бы время при чтении.
        encodeDefaults = true
    }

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
    suspend fun add(smsId: String, phone: String, text: String, statusAt: Long = System.currentTimeMillis()): Boolean {
        var added = false
        store.updateData { q ->
            val idx = q.outgoing.indexOfFirst { it.smsId == smsId }
            added = idx < 0
            if (idx >= 0) {
                // Сервер переоткрыл задачу — значит текущего статуса он не знает, шлём заново.
                val list = q.outgoing.toMutableList()
                list[idx] = list[idx].copy(synced = false)
                return@updateData q.copy(outgoing = list)
            }
            // Предела у файла нет намеренно (§2): длину ограничивает сервер, не выдавая
            // сверх queue_capacity, а остальное — недосланные отчёты, которые уедут при
            // первом же соединении. Вытеснение по переполнению молча уносило самую старую
            // запись, а вместе с ней — защиту от повторной отправки (§17, §18).
            q.copy(outgoing = listOf(PendingSmsStatus(smsId, phone, text, SmsStatus.ON_DEVICE, statusAt = statusAt, submissionPending = true)) + q.outgoing)
        }
        return added
    }

    /** Снимает запрет синхронизации после нормального возврата вызова отправки Android. */
    suspend fun markSubmitted(smsId: String) {
        store.updateData { q ->
            q.copy(outgoing = q.outgoing.map { item ->
                if (item.smsId == smsId && item.submissionPending) {
                    item.copy(submissionPending = false)
                } else item
            })
        }
    }

    suspend fun updateStatus(smsId: String, status: SmsStatus, error: String?, simSlot: Int?, statusAt: Long = System.currentTimeMillis()) {
        store.updateData { q ->
            val idx = q.outgoing.indexOfFirst { it.smsId == smsId }
            if (idx < 0) return@updateData q
            val list = q.outgoing.toMutableList()
            // simSlot = null оставляет ранее сохранённый: ресивер не всегда может его разрешить.
            list[idx] = list[idx].copy(
                status = status,
                statusAt = if (status == list[idx].status) list[idx].statusAt else statusAt,
                error = error,
                simSlot = simSlot ?: list[idx].simSlot,
                synced = false,
                submissionPending = false,
            )
            q.copy(outgoing = list)
        }
    }

    /**
     * Сервер подтвердил [status]. Запись живёт, пока по ней есть работа или
     * несинхронизированный статус (§17) — то есть только в ON_DEVICE. Подтверждённый
     * `sent` означает, что работа закончена и отчитываться больше не о чем: держать запись
     * до ответа оператора значило бы копить её ради callback'а, который может не прийти.
     * Поздний `delivered` воссоздаст запись через [addReport].
     *
     * Compare-and-set по статусу, а не голое synced = true: пока запрос был в сети, broadcast мог
     * записать более поздний статус — подтверждение относится к прошлому состоянию и должно
     * пройти мимо, иначе новый статус на сервер никогда не уедет.
     */
    suspend fun confirmSynced(smsId: String, status: SmsStatus) {
        store.updateData { q ->
            val idx = q.outgoing.indexOfFirst { it.smsId == smsId }
            if (idx < 0 || q.outgoing[idx].status != status || q.outgoing[idx].submissionPending) return@updateData q
            if (status != SmsStatus.ON_DEVICE) {
                return@updateData q.copy(outgoing = q.outgoing.filterNot { it.smsId == smsId })
            }
            val list = q.outgoing.toMutableList()
            list[idx] = list[idx].copy(synced = true)
            q.copy(outgoing = list)
        }
    }

    /**
     * Поздний отчёт по записи, которой в очереди уже нет: подтверждённый `sent` её удалил,
     * а оператор ответил позже (§17). Создаём «только отчёт» из данных intent'а и дописываем
     * в ХВОСТ — к самым старым, чтобы она уехала в общем порядке досылки, а не вперёд работы.
     */
    suspend fun addReport(smsId: String, status: SmsStatus, error: String?, simSlot: Int?, phone: String = "", statusAt: Long = System.currentTimeMillis()) {
        store.updateData { q ->
            if (q.outgoing.any { it.smsId == smsId }) return@updateData q
            q.copy(outgoing = q.outgoing + PendingSmsStatus(
                smsId = smsId, phone = phone, status = status, error = error, simSlot = simSlot, statusAt = statusAt,
            ))
        }
    }

    suspend fun addIncoming(item: PendingIncomingSms) {
        store.updateData { q -> q.copy(incoming = q.incoming + item) }
    }

    /**
     * Убирает первые [count] входящих — ровно тот префикс, что успешно ушёл на сервер.
     * Не replaceIncoming(emptyList()): пока запрос висел в сети, приёмник мог дописать
     * в хвост новую SMS, и очистка «всего» унесла бы её неотправленной.
     */
    suspend fun dropIncoming(count: Int) {
        store.updateData { q -> q.copy(incoming = q.incoming.drop(count)) }
    }

    suspend fun replaceIncoming(items: List<PendingIncomingSms>) {
        store.updateData { q -> q.copy(incoming = items) }
    }

    suspend fun clearOutgoing() {
        store.updateData { q -> q.copy(outgoing = emptyList()) }
    }
}
