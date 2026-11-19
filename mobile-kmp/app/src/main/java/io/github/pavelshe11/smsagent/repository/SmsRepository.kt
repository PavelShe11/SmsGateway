package io.github.pavelshe11.smsagent.repository

import dev.zacsweers.metro.Inject
import dev.zacsweers.metro.SingleIn
import io.github.pavelshe11.smsagent.data.AccountSettings
import io.github.pavelshe11.smsagent.data.AccountSettingsStorage
import io.github.pavelshe11.smsagent.data.AppStorage
import io.github.pavelshe11.smsagent.data.DeviceInfo
import io.github.pavelshe11.smsagent.data.GatewayApiClient
import io.github.pavelshe11.smsagent.data.GatewayWsClient
import io.github.pavelshe11.smsagent.data.PendingIncomingSms
import io.github.pavelshe11.smsagent.data.PendingSmsStatus
import io.github.pavelshe11.smsagent.data.RateLimitedException
import io.github.pavelshe11.smsagent.data.SmsQueueStorage
import io.github.pavelshe11.smsagent.data.SmsStatus
import io.github.pavelshe11.smsagent.data.UnauthorizedException
import io.github.pavelshe11.smsagent.di.AppGraph
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.emptyFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** Не больше серверного max=500; сотня статусов — один короткий запрос. */
private const val STATUS_BATCH_SIZE = 100

data class QueueTransfer(
    val requesting: Boolean = false,
    val retryPending: Boolean = false,
)

// ponytail: без предела повторов — на 429 темп задаёт сервер, а сеть и 401 выходят из
// цикла сразу. Лок аккаунта на паузе держится: ждёт только тот же sync-воркер.
internal suspend fun <T> retryOnRateLimit(call: suspend () -> Result<T>): Result<T> {
    while (true) {
        val result = call()
        val limited = result.exceptionOrNull() as? RateLimitedException ?: return result
        delay(limited.retryAfter)
    }
}

@Inject
@SingleIn(AppGraph::class)
class SmsRepository(
    private val queueStorage: SmsQueueStorage,
    private val settingsStorage: AccountSettingsStorage,
    private val apiClient: GatewayApiClient,
    private val appStorage: AppStorage,
    private val accountRepository: AccountRepository,
) {
    // Запись в очередь и выход в сеть разделены намеренно: enqueue/updateStatus/saveIncomingSms
    // трогают только диск — их зовут broadcast-ресиверы, а ресивер ничего не отправляет. В сеть
    // ходят только flush/syncAll, и зовёт их sync-воркер в GatewayForegroundService, живущий
    // ровно одну WS-сессию. Исключение — дренаж осиротевших очередей: он зовёт flush из стора
    // без всякой сессии, и это осознанно (см. план 2026-09-23).

    private val transfers = MutableStateFlow<Map<String, QueueTransfer>>(emptyMap())
    val queueTransfers = transfers.asStateFlow()

    private suspend fun <T> transfer(userId: String, call: suspend () -> Result<T>): Result<T> {
        transfers.update { it + (userId to QueueTransfer(requesting = true)) }
        var retryPending = false
        try {
            val result = call()
            result.exceptionOrNull()?.let { error ->
                if (error is CancellationException) throw error
            }
            retryPending = result.isFailure
            return result
        } catch (error: CancellationException) {
            throw error
        } catch (error: Exception) {
            retryPending = true
            return Result.failure(error)
        } finally {
            transfers.update { current ->
                if (retryPending) current + (userId to QueueTransfer(retryPending = true))
                else current - userId
            }
        }
    }

    // Лок на аккаунт: SmsSentReceiver, SmsDeliveredReceiver и SmsSender срабатывают независимо
    // и зовут flush одновременно. Общий лок на все аккаунты не годится — дренаж осиротевшего
    // аккаунта уходит в сетевые таймауты и держал бы активный.
    private val locksGuard = Mutex()
    private val locks = mutableMapOf<String, Mutex>()

    private suspend fun lockFor(userId: String): Mutex =
        locksGuard.withLock { locks.getOrPut(userId) { Mutex() } }

    // WHY: не эмитим пустоту — см. AccountRepository.activeSettings.
    val activeOutgoing: Flow<List<PendingSmsStatus>> = appStorage.activeUserId.flatMapLatest { id ->
        if (id == null) emptyFlow() else queueStorage.forAccount(id).outgoing
    }

    // WHY: симметрично activeOutgoing — incoming в SmsQueue уже существует и наполняется через
    // saveIncomingSms/syncAll, но до сих пор ни разу не был выведен наружу поверх активного аккаунта.
    val activeIncoming: Flow<List<PendingIncomingSms>> = appStorage.activeUserId.flatMapLatest { id ->
        if (id == null) emptyFlow() else queueStorage.forAccount(id).incoming
    }

    /** @return true — задача новая и её нужно физически отправить; false — дубль, статус просто досылается заново. */
    suspend fun enqueue(userId: String, smsId: String, phone: String, text: String, statusAt: Long = System.currentTimeMillis()): Boolean =
        queueStorage.forAccount(userId).add(smsId, phone, text, statusAt)

    suspend fun markSubmitted(userId: String, smsId: String) = accountRepository.withAccountSession(userId) {
        if (!settingsStorage.exists(userId)) return@withAccountSession
        queueStorage.forAccount(userId).markSubmitted(smsId)
    }

    /** Ручная очистка разделяет лок и с syncAll: старый ответ не удалит новые входящие. */
    suspend fun clearActiveQueue(outgoing: Boolean) {
        val userId = appStorage.activeUserId.first() ?: return
        lockFor(userId).withLock {
            accountRepository.withAccountSession(userId) {
                if (appStorage.activeUserId.first() != userId || !settingsStorage.exists(userId)) {
                    return@withAccountSession
                }
                val queue = queueStorage.forAccount(userId)
                if (outgoing) queue.clearOutgoing() else queue.replaceIncoming(emptyList())
            }
        }
    }

    suspend fun updateStatus(
        userId: String,
        smsId: String,
        status: SmsStatus,
        error: String? = null,
        simSlot: Int? = null,
        /** Нужен только воссозданной записи — у живой телефон уже есть. */
        phone: String = "",
        statusAt: Long = System.currentTimeMillis(),
    ) = accountRepository.withAccountSession(userId) {
        // Аккаунт отдренирован и забыт: отчитываться уже нечем и некуда. Без этой проверки
        // поздний delivered воссоздал бы через addReport файл очереди-сироту без настроек —
        // при следующем старте дренаж нашёл бы его на диске и крутил бы вечно.
        if (!settingsStorage.exists(userId)) return@withAccountSession
        val queue = queueStorage.forAccount(userId)
        val current = queue.outgoing.first().find { it.smsId == smsId }
        if (current == null) {
            // Записи нет — её удалил подтверждённый sent, а оператор ответил позже (§17).
            // Только для ответа оператора: на любом другом статусе отсутствие записи значит
            // чужой или стухший intent, и создавать под него запись нечего.
            if (status == SmsStatus.DELIVERED || status == SmsStatus.DELIVERY_ERROR) {
                queue.addReport(smsId, status, error, simSlot, phone, statusAt)
            }
            return@withAccountSession
        }
        if (status.rank <= current.status.rank) return@withAccountSession

        queue.updateStatus(smsId, status, error, simSlot, statusAt)
    }

    suspend fun saveIncomingSms(
        userId: String,
        correspondentPhoneNumber: String,
        message: String,
        simInfo: DeviceInfo.SimInfo?,
        statusAt: Long = System.currentTimeMillis(),
    ) {
        val item = PendingIncomingSms(correspondentPhoneNumber, message, simInfo?.toWire(), statusAt)
        // Только на диск — в сеть НЕ ходим. Вызывает это ресивер, держащий broadcast через
        // goAsync(), а у SMS_DELIVER/SMS_RECEIVED стоит FLAG_RECEIVER_FOREGROUND, то есть
        // лимит 10 с; недоступный сервер съедает их одним connect-таймаутом и ловит ANR.
        // Досылкой занимается sync-воркер сервиса, пока жива сессия, — очередь на диске
        // ничего не теряет.
        queueStorage.forAccount(userId).addIncoming(item)
    }

    private fun DeviceInfo.SimInfo.toWire() =
        GatewayWsClient.SimInfo(slot, operator, carrierId, phoneNumber)

    /**
     * Досылает все неподтверждённые статусы аккаунта и убирает отработавшие записи.
     *
     * @return failure с [UnauthorizedException], если сервер отверг устройство — досылать больше некуда.
     */
    suspend fun flush(userId: String): Result<Unit> = lockFor(userId).withLock { flushLocked(userId) }

    internal suspend fun flush(userId: String, session: AccountSettings): Result<Unit> =
        lockFor(userId).withLock { flushLocked(userId, session) }

    /** Only outgoing acknowledgements form the connection's readiness barrier. */
    suspend fun synchronizeBeforeReady(userId: String): Result<Unit> = lockFor(userId).withLock {
        do {
            currentCoroutineContext().ensureActive()
            val result = flushLocked(userId)
            if (result.isFailure) return@withLock result
        } while (queueStorage.forAccount(userId).outgoing.first().any { it.readyToSync })
        Result.success(Unit)
    }

    // WHY: входящие обязаны идти под тем же локом, что и статусы — sync-воркер просыпается и по
    // изменению очереди, и по таймеру, а два одновременных прохода отправили бы один и тот же
    // префикс incoming дважды, то есть развели бы на сервере дубли SMS.
    /** Статусы исходящих + накопленные входящие одним проходом. Единственный вызывающий — sync-воркер сервиса. */
    suspend fun syncAll(userId: String): Result<Unit> = lockFor(userId).withLock {
        val flushed = flushLocked(userId)
        if (flushed.isFailure) return@withLock flushed
        val queue = queueStorage.forAccount(userId)
        val incoming = queue.incoming.first()
        if (incoming.isEmpty()) return@withLock Result.success(Unit)
        val account = settingsStorage.forAccount(userId).data.first()
        retryOnRateLimit {
            transfer(userId) {
                apiClient.sendSmsAll(incoming, token = account.deviceToken, baseUrl = account.serverUrl)
            }
        }.onSuccess { queue.dropIncoming(incoming.size) }
    }

    // WHY: Mutex нереентрантный, поэтому тело вынесено сюда — иначе syncAll встал бы на
    // собственном локе насмерть.
    private suspend fun flushLocked(userId: String, drainSession: AccountSettings? = null): Result<Unit> {
        val account = drainSession ?: settingsStorage.forAccount(userId).data.first()
        // Токена нет — устройство для этого аккаунта не авторизовано, слать нечем. Дренаж
        // читает тот же признак: иначе осиротевшая очередь (файл настроек уже удалён) держала
        // бы drainUntilEmpty в вечном цикле — ни пустой очереди, ни 401, то есть без выхода.
        if (account.deviceToken.isEmpty()) return Result.failure(UnauthorizedException())
        // Read and apply drain work only while the captured account session is still current.
        val (queue, pending) = withFlushSession(userId, drainSession) {
            val queue = queueStorage.forAccount(userId)
            queue to queue.outgoing.first().filter { it.readyToSync }
        } ?: return Result.success(Unit)
        for (chunk in pending.chunked(STATUS_BATCH_SIZE)) {
            val confirmed = retryOnRateLimit {
                if (drainSession != null && accountRepository.withDrainSession(userId, drainSession) { Unit } == null) {
                    return@retryOnRateLimit Result.success(emptySet())
                }
                transfer(userId) {
                    apiClient.updateSmsStatuses(chunk, token = account.deviceToken, baseUrl = account.serverUrl)
                }
            }.getOrElse { e ->
                // Сеть или сбой сервера — следующие пачки упадут так же; повторит sync-воркер.
                if (e is CancellationException) throw e
                return Result.failure(e)
            }
            withFlushSession(userId, drainSession) {
                chunk.filter { it.smsId in confirmed }.forEach { queue.confirmSynced(it.smsId, it.status) }
            } ?: return Result.success(Unit)
            if (chunk.any { it.smsId !in confirmed }) {
                transfers.update { it + (userId to QueueTransfer(retryPending = true)) }
                return Result.failure(IllegalStateException("Unconfirmed SMS statuses"))
            }
        }
        return Result.success(Unit)
    }
    private suspend fun <T : Any> withFlushSession(
        userId: String,
        drainSession: AccountSettings?,
        action: suspend () -> T,
    ): T? = if (drainSession == null) action() else accountRepository.withDrainSession(userId, drainSession, action)
}
