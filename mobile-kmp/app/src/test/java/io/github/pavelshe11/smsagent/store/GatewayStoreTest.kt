package io.github.pavelshe11.smsagent.store

import com.arkivanov.mvikotlin.main.store.DefaultStoreFactory
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.data.*
import io.github.pavelshe11.smsagent.repository.AccountRepository
import io.github.pavelshe11.smsagent.repository.SmsRepository
import io.github.pavelshe11.smsagent.repository.QueueTransfer
import io.mockk.*
import kotlinx.coroutines.*
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.*
import org.junit.After
import org.junit.Assert.*
import org.junit.Before
import org.junit.Test

/** Characterization tests: only the public Store contract, with network and disk replaced. */
@OptIn(ExperimentalCoroutinesApi::class)
class GatewayStoreTest {
    private val scheduler = TestCoroutineScheduler()
    private val dispatcher = StandardTestDispatcher(scheduler)
    private val storage = mockk<AppStorage>()
    private val accounts = mockk<AccountRepository>()
    private val sms = mockk<SmsRepository>()
    private val ws = mockk<GatewayWsClient>()
    private val device = mockk<DeviceInfo>()
    private val permissions = mockk<SmsPermissionChecker>()
    private val activeUser = MutableStateFlow<String?>("current")
    private val requested = MutableStateFlow(false)
    private val risk = MutableStateFlow(true)
    private val settings = MutableStateFlow<AccountSettings?>(AccountSettings(
        deviceToken = "token", deviceName = "Phone", shortDeviceId = "agent",
        serverUrl = "https://old.example/api", panelUrl = "https://panel.example", queueCapacity = 5,
    ))
    private val status = MutableStateFlow(GatewayWsClient.Status.DISABLE)
    private val outgoing = MutableStateFlow<List<PendingSmsStatus>>(emptyList())
    private val incoming = MutableStateFlow<List<PendingIncomingSms>>(emptyList())
    private val transfers = MutableStateFlow<Map<String, QueueTransfer>>(emptyMap())
    private var accountIds = emptySet<String>()
    private var granted = true
    private lateinit var store: GatewayStore
    private var dispatchersMocked = false
    private val uncaught = mutableListOf<Throwable>()
    private lateinit var originalHandler: Thread.UncaughtExceptionHandler

    @Before
    fun setUp() {
        originalHandler = Thread.currentThread().uncaughtExceptionHandler
        Thread.currentThread().uncaughtExceptionHandler = Thread.UncaughtExceptionHandler { _, error -> uncaught += error }
        Dispatchers.setMain(dispatcher)
        every { storage.activeUserId } returns activeUser
        every { storage.connectionRequested } returns requested
        every { storage.riskAccepted } returns risk
        coEvery { storage.saveConnectionRequested(any()) } coAnswers { requested.value = firstArg() }
        coEvery { storage.saveActiveUserId(any()) } coAnswers { activeUser.value = firstArg() }
        every { accounts.activeSettings } returns settings
        every { accounts.accountIds } answers { accountIds }
        coEvery { accounts.activeSettingsOrNull() } coAnswers { settings.value }
        coEvery { accounts.settingsForAccount(any()) } coAnswers { settings.value!! }
        coEvery { accounts.updateActive(any()) } coAnswers {
            settings.value = firstArg<(AccountSettings) -> AccountSettings>()(settings.value!!)
        }
        coEvery { accounts.unbind(any()) } returns Result.success(Unit)
        coEvery { accounts.forget(any()) } returns Unit
        every { sms.activeOutgoing } returns outgoing
        every { sms.activeIncoming } returns incoming
        every { sms.queueTransfers } returns transfers
        coEvery { sms.syncAll(any()) } returns Result.success(Unit)
        coEvery { sms.clearIncoming(any()) } returns Unit
        coEvery { sms.isQueueEmpty(any()) } returns true
        coEvery { sms.flush(any()) } returns Result.success(Unit)
        every { ws.status } returns status
        every { ws.ready } returns MutableStateFlow(true)
        coEvery { sms.synchronizeBeforeReady(any()) } returns Result.success(Unit)
        coEvery { ws.connect(any(), any(), any(), any(), any()) } coAnswers { status.value = GatewayWsClient.Status.CONNECTED }
        coEvery { ws.disconnect() } coAnswers { status.value = GatewayWsClient.Status.DISABLE }
        every { device.getAppVersion() } returns "1.0"
        every { permissions.isSmsGranted() } answers { granted }
        mockDispatchers()
    }

    private fun mockDispatchers() {
        mockkStatic(Dispatchers::class)
        every { Dispatchers.IO } returns dispatcher
        every { Dispatchers.Default } returns dispatcher
        dispatchersMocked = true
    }

    // MockK's coroutine DSL uses Default internally; do not record that as a dependency call.
    private inline fun <T> recording(block: () -> T): T {
        val restore = dispatchersMocked
        if (restore) unmockkStatic(Dispatchers::class)
        return try { block() } finally { if (restore) mockDispatchers() }
    }

    private fun <T> coEvery(block: suspend MockKMatcherScope.() -> T): MockKStubScope<T, T> =
        recording { io.mockk.coEvery(block) }

    private fun coVerify(exactly: Int = -1, block: suspend MockKVerificationScope.() -> Unit) =
        recording { io.mockk.coVerify(exactly = exactly, verifyBlock = block) }

    private fun coVerifyOrder(block: suspend MockKVerificationScope.() -> Unit) =
        recording { io.mockk.coVerifyOrder(verifyBlock = block) }

    @After
    fun tearDown() {
        if (::store.isInitialized) store.dispose()
        scheduler.runCurrent()
        unmockkStatic(Dispatchers::class)
        Dispatchers.resetMain()
        Thread.currentThread().uncaughtExceptionHandler = originalHandler
        assertEquals("Unexpected coroutine failures: $uncaught", emptyList<Throwable>(), uncaught)
    }

    private fun start() {
        store = DefaultStoreFactory().createGatewayStore(ws, storage, device, sms, accounts, permissions)
        scheduler.runCurrent()
    }

    private fun tick(ms: Long) {
        scheduler.advanceTimeBy(ms)
        scheduler.runCurrent()
    }

    private fun accept(intent: GatewayIntent) {
        store.accept(intent)
        scheduler.runCurrent()
    }

    @Test
    fun `queue status follows connection request failure and completion in store`() {
        outgoing.value = listOf(PendingSmsStatus("one", status = SmsStatus.SENT))
        start()
        assertEquals(QueueStatus.OFFLINE, store.state.queueStatus)
        status.value = GatewayWsClient.Status.CONNECTED
        scheduler.runCurrent()
        assertEquals(QueueStatus.WAITING, store.state.queueStatus)
        transfers.value = mapOf("current" to QueueTransfer(requesting = true))
        scheduler.runCurrent()
        tick(250)
        assertEquals(QueueStatus.SYNCING, store.state.queueStatus)
        transfers.value = mapOf("current" to QueueTransfer(retryPending = true))
        scheduler.runCurrent()
        assertEquals(QueueStatus.RETRY, store.state.queueStatus)
        status.value = GatewayWsClient.Status.DISABLE
        scheduler.runCurrent()
        assertEquals(QueueStatus.OFFLINE, store.state.queueStatus)
        outgoing.value = emptyList()
        scheduler.runCurrent()
        assertEquals(QueueStatus.IDLE, store.state.queueStatus)
    }

    @Test
    fun `short requests do not flash syncing in store state`() {
        outgoing.value = listOf(PendingSmsStatus("one", status = SmsStatus.SENT))
        status.value = GatewayWsClient.Status.CONNECTED
        start()
        transfers.value = mapOf("current" to QueueTransfer(requesting = true))
        scheduler.runCurrent()
        assertEquals(QueueStatus.WAITING, store.state.queueStatus)
        tick(100)
        transfers.value = emptyMap()
        scheduler.runCurrent()
        tick(500)
        assertEquals(QueueStatus.WAITING, store.state.queueStatus)
    }

    @Test
    fun `unrelated account updates do not restart syncing delay`() {
        outgoing.value = listOf(PendingSmsStatus("one", status = SmsStatus.SENT))
        status.value = GatewayWsClient.Status.CONNECTED
        start()
        transfers.value = mapOf("current" to QueueTransfer(requesting = true))
        scheduler.runCurrent()
        tick(249)
        assertEquals(QueueStatus.WAITING, store.state.queueStatus)
        transfers.value += "old" to QueueTransfer(requesting = true)
        scheduler.runCurrent()
        tick(1)
        assertEquals(QueueStatus.SYNCING, store.state.queueStatus)
        transfers.value = emptyMap()
        scheduler.runCurrent()
        assertEquals(QueueStatus.WAITING, store.state.queueStatus)
    }

    @Test
    fun `queue activity belongs only to selected account`() {
        outgoing.value = listOf(PendingSmsStatus("one", status = SmsStatus.SENT))
        transfers.value = mapOf("old" to QueueTransfer(requesting = true))
        start()
        tick(250)
        assertEquals(QueueStatus.OFFLINE, store.state.queueStatus)
        transfers.value += "current" to QueueTransfer(requesting = true)
        scheduler.runCurrent()
        tick(250)
        assertEquals(QueueStatus.SYNCING, store.state.queueStatus)
        transfers.value -= "old"
        scheduler.runCurrent()
        assertEquals(QueueStatus.SYNCING, store.state.queueStatus)
        activeUser.value = "next"
        scheduler.runCurrent()
        assertEquals(QueueStatus.OFFLINE, store.state.queueStatus)
        assertFalse(store.state.queueStatus.pulse)
    }

    @Test
    fun `store starts during an active request and keeps status between subscribers`() {
        transfers.value = mapOf("current" to QueueTransfer(requesting = true))
        start()
        tick(250)
        assertEquals(QueueStatus.SYNCING, store.state.queueStatus)
        val observed = mutableListOf<QueueStatus>()
        val first = store.states(com.arkivanov.mvikotlin.core.rx.observer { observed += it.queueStatus })
        first.dispose()
        val second = store.states(com.arkivanov.mvikotlin.core.rx.observer { observed += it.queueStatus })
        second.dispose()
        assertEquals(listOf(QueueStatus.SYNCING, QueueStatus.SYNCING), observed)
        transfers.value = emptyMap()
        scheduler.runCurrent()
        assertEquals(QueueStatus.IDLE, store.state.queueStatus)
    }

    @Test
    fun `initial sync retries failures and uses captured account`() {
        coEvery { sms.synchronizeBeforeReady("current") } returnsMany listOf(
            Result.failure(IllegalStateException("offline")), Result.success(Unit),
        )
        coEvery { ws.connect(any(), any(), any(), any(), any()) } coAnswers {
            status.value = GatewayWsClient.Status.CONNECTED
            thirdArg<suspend () -> Unit>().invoke()
        }
        start()
        accept(GatewayIntent.StartConnection)
        coVerify { accounts.settingsForAccount("current") }
        coVerify(exactly = 1) { sms.synchronizeBeforeReady("current") }
        tick(15_000)
        coVerify(exactly = 2) { sms.synchronizeBeforeReady("current") }
    }

    @Test
    fun `initial unauthorized sync detaches instead of opening ready`() {
        coEvery { sms.synchronizeBeforeReady("current") } returns Result.failure(UnauthorizedException())
        coEvery { ws.connect(any(), any(), any(), any(), any()) } coAnswers {
            status.value = GatewayWsClient.Status.CONNECTED
            thirdArg<suspend () -> Unit>().invoke()
        }
        start()
        accept(GatewayIntent.StartConnection)
        assertNull(activeUser.value)
        assertFalse(store.state.connectionRequested)
    }

    @Test
    fun `account change during settings read retries with the new account`() {
        val read = CompletableDeferred<AccountSettings>()
        coEvery { accounts.settingsForAccount("current") } coAnswers { read.await() }
        start()
        accept(GatewayIntent.StartConnection)
        activeUser.value = "next"
        scheduler.runCurrent()
        read.complete(settings.value!!)
        tick(30_000)
        coVerify(exactly = 1) { ws.connect(any(), any(), any(), any(), "next") }
        assertTrue(store.state.connectionRequested)
    }

    @Test
    fun `stop while settings read is suspended prevents connecting afterwards`() {
        val read = CompletableDeferred<AccountSettings>()
        coEvery { accounts.settingsForAccount("current") } coAnswers { read.await() }
        start()
        accept(GatewayIntent.StartConnection)
        accept(GatewayIntent.StopConnection)
        read.complete(settings.value!!)
        tick(30_000)
        coVerify(exactly = 0) { ws.connect(any(), any(), any(), any(), any()) }
        assertFalse(store.state.isConnected)
    }

    @Test
    fun `bootstrap exposes account queues and connection status and observes later changes`() {
        outgoing.value = listOf(
            PendingSmsStatus("pending", status = SmsStatus.ON_DEVICE),
            PendingSmsStatus("sent", status = SmsStatus.SENT),
        )
        incoming.value = listOf(PendingIncomingSms("123", "hello"))
        start()
        with(store.state) {
            assertEquals("Phone", deviceName)
            assertEquals("agent", agentId)
            assertEquals("1.0", appVersion)
            assertEquals(settings.value!!.serverUrl, serverUrl)
            assertEquals(serverUrl, urlDraft)
            assertEquals("https://panel.example", panelUrl)
            assertEquals(5, queueCapacity)
            assertTrue(isSendingEnabled)
            assertEquals(1, queueCount)
            assertEquals(outgoing.value, outgoingQueue)
            assertEquals(incoming.value, incomingQueue)
            assertFalse(isConnected)
            assertFalse(connectionRequested)
        }
        settings.value = settings.value!!.copy(deviceName = "Renamed", queueCapacity = 9, isSendingEnabled = false)
        outgoing.value = emptyList()
        incoming.value = emptyList()
        status.value = GatewayWsClient.Status.CONNECTED
        scheduler.runCurrent()
        assertEquals("Renamed", store.state.deviceName)
        assertEquals(9, store.state.queueCapacity)
        assertFalse(store.state.isSendingEnabled)
        assertEquals(0, store.state.queueCount)
        assertTrue(store.state.outgoingQueue.isEmpty())
        assertTrue(store.state.incomingQueue.isEmpty())
        assertTrue(store.state.isConnected)
    }

    @Test
    fun `cold unbound start stops connection without showing detached notice`() {
        activeUser.value = null
        settings.value = null
        start()
        assertEquals(UnbindPhase.NONE, store.state.unbindPhase)
        assertEquals("", store.state.deviceName)
        assertNull(store.state.serverUrl)
        assertFalse(store.state.connectionRequested)
        coVerify { ws.disconnect() }
        coVerify(exactly = 0) { ws.connect(any(), any(), any(), any(), any()) }
    }

    @Test
    fun `saved connection request resumes connection`() {
        requested.value = true
        start()
        assertTrue(store.state.connectionRequested)
        assertTrue(store.state.isConnected)
        coVerify(exactly = 1) { ws.connect("https://old.example/api", "token", any(), any(), any()) }
    }

    @Test
    fun `start is idempotent and stop persists intent and prevents reconnect`() {
        start()
        accept(GatewayIntent.StartConnection)
        accept(GatewayIntent.StartConnection)
        assertTrue(requested.value)
        assertTrue(store.state.isConnected)
        coVerify(exactly = 1) { ws.connect(any(), any(), any(), any(), any()) }
        accept(GatewayIntent.StopConnection)
        tick(30_000)
        assertFalse(requested.value)
        assertFalse(store.state.connectionRequested)
        assertFalse(store.state.isConnected)
        coVerify(exactly = 1) { ws.connect(any(), any(), any(), any(), any()) }
    }

    @Test
    fun `starting an already connected client does not open another connection`() {
        status.value = GatewayWsClient.Status.CONNECTED
        start()
        accept(GatewayIntent.StartConnection)
        assertTrue(store.state.connectionRequested)
        coVerify(exactly = 0) { ws.connect(any(), any(), any(), any(), any()) }
    }

    @Test
    fun `connection waits for every prerequisite and rereads it after five seconds`() {
        val valid = settings.value!!
        val cases = listOf<() -> Unit>(
            { settings.value = AccountSettings() },
            { settings.value = valid.copy(deviceToken = "") },
            { settings.value = valid.copy(serverUrl = "") },
            { risk.value = false },
            { granted = false },
        )
        start()
        for (block in cases) {
            block()
            accept(GatewayIntent.StartConnection)
            tick(4_999)
            coVerify(exactly = 0) { ws.connect(any(), any(), any(), any(), any()) }
            settings.value = valid
            risk.value = true
            granted = true
            tick(1)
            assertTrue(store.state.isConnected)
            accept(GatewayIntent.StopConnection)
            tick(6_000)
            clearMocks(ws, answers = false)
        }
    }

    @Test
    fun `failed connections back off to six seconds and keep retrying`() {
        val attempts = mutableListOf<Long>()
        coEvery { ws.connect(any(), any(), any(), any(), any()) } coAnswers {
            attempts += scheduler.currentTime
            throw IllegalStateException("offline")
        }
        start()
        accept(GatewayIntent.StartConnection)
        for (delay in listOf(300L, 300L, 1_000L, 2_000L, 4_000L, 6_000L, 6_000L)) tick(delay)
        assertEquals(listOf(0L, 300L, 600L, 1_600L, 3_600L, 7_600L, 13_600L, 19_600L), attempts)
    }

    @Test
    fun `cancellation of connect is not retried`() {
        coEvery { ws.connect(any(), any(), any(), any(), any()) } throws CancellationException("cancelled")
        start()
        accept(GatewayIntent.StartConnection)
        tick(30_000)
        coVerify(exactly = 1) { ws.connect(any(), any(), any(), any(), any()) }
    }

    @Test
    fun `server disconnect reconnects with fresh credentials`() {
        start()
        accept(GatewayIntent.StartConnection)
        settings.value = settings.value!!.copy(deviceToken = "new-token", serverUrl = "https://new.example/api")
        status.value = GatewayWsClient.Status.DISABLE
        scheduler.runCurrent()
        tick(299)
        coVerify(exactly = 1) { ws.connect(any(), any(), any(), any(), any()) }
        tick(1)
        coVerify { ws.connect("https://new.example/api", "new-token", any(), any(), any()) }
    }

    @Test
    fun `url validation rejects empty spaces and missing scheme without writing or disconnecting`() {
        start()
        val cases = listOf(
            "  " to R.string.settings_url_required,
            "https://bad address" to R.string.settings_url_spaces,
            "example.com" to R.string.settings_url_scheme,
        )
        for ((url, error) in cases) {
            accept(GatewayIntent.SaveServerUrl(url))
            assertEquals(error, store.state.urlError)
        }
        coVerify(exactly = 0) { accounts.updateActive(any()) }
        coVerify(exactly = 0) { ws.disconnect() }
        accept(GatewayIntent.UpdateUrlDraft("new draft"))
        assertEquals("new draft", store.state.urlDraft)
        assertNull(store.state.urlError)
    }

    @Test
    fun `saving url trims it disconnects and leaves stopped gateway stopped`() {
        start()
        for (url in listOf("https://new.example/api", "http://local.example/api")) {
            accept(GatewayIntent.SaveServerUrl("  $url  "))
            assertEquals(url, settings.value!!.serverUrl)
            assertEquals(url, store.state.urlDraft)
            assertNull(store.state.urlError)
            assertFalse(store.state.connectionRequested)
        }
        coVerify(exactly = 2) { ws.disconnect() }
        coVerify(exactly = 0) { ws.connect(any(), any(), any(), any(), any()) }
    }

    @Test
    fun `saving url while connected resumes at the new address`() {
        start()
        accept(GatewayIntent.StartConnection)
        accept(GatewayIntent.SaveServerUrl("https://new.example/api"))
        tick(300)
        assertTrue(store.state.connectionRequested)
        coVerify { ws.connect("https://new.example/api", "token", any(), any(), any()) }
    }

    @Test
    fun `sync runs only during connection retries failures and reacts to both queues`() {
        start()
        tick(20_000)
        coVerify(exactly = 0) { sms.syncAll(any()) }
        status.value = GatewayWsClient.Status.CONNECTED
        scheduler.runCurrent()
        coEvery { sms.syncAll("current") } returns Result.failure(IllegalStateException("offline"))
        tick(2_000)
        coVerify(exactly = 1) { sms.syncAll("current") }
        tick(15_000)
        coVerify(exactly = 2) { sms.syncAll("current") }
        outgoing.value = listOf(PendingSmsStatus("one", status = SmsStatus.ON_DEVICE))
        scheduler.runCurrent()
        tick(2_000)
        incoming.value = listOf(PendingIncomingSms("123", "hello"))
        scheduler.runCurrent()
        tick(2_000)
        coVerify(exactly = 4) { sms.syncAll("current") }
        status.value = GatewayWsClient.Status.DISABLE
        scheduler.runCurrent()
        tick(30_000)
        coVerify(exactly = 4) { sms.syncAll("current") }
        status.value = GatewayWsClient.Status.CONNECTED
        scheduler.runCurrent()
        tick(2_000)
        coVerify(exactly = 5) { sms.syncAll("current") }
    }

    @Test
    fun `sync stays pinned and account switch requires a new connection`() {
        start()
        status.value = GatewayWsClient.Status.CONNECTED
        scheduler.runCurrent()
        tick(2_000)
        activeUser.value = "second"
        scheduler.runCurrent()
        tick(15_000)
        coVerify { ws.disconnect() }
        coVerify(exactly = 0) { sms.syncAll("second") }
        status.value = GatewayWsClient.Status.CONNECTED
        scheduler.runCurrent()
        tick(2_000)
        coVerify(exactly = 1) { sms.syncAll("second") }
        // Hold the detach handler so the worker itself sees the missing account.
        coEvery { storage.saveConnectionRequested(false) } coAnswers { awaitCancellation() }
        activeUser.value = null
        scheduler.runCurrent()
        tick(15_000)
        coVerify(exactly = 2) { sms.syncAll(any()) }
    }

    @Test
    fun `server detach stops gateway and shows notice for three seconds`() {
        start()
        accept(GatewayIntent.StartConnection)
        activeUser.value = null
        scheduler.runCurrent()
        assertFalse(store.state.connectionRequested)
        assertFalse(store.state.isConnected)
        assertEquals(UnbindPhase.DETACHED, store.state.unbindPhase)
        tick(2_999)
        assertEquals(UnbindPhase.DETACHED, store.state.unbindPhase)
        tick(1)
        assertEquals(UnbindPhase.NONE, store.state.unbindPhase)
    }

    @Test
    fun `local unbind stops first shows success before clearing account and suppresses detached notice`() {
        start()
        accept(GatewayIntent.StartConnection)
        coEvery { accounts.unbind("current") } coAnswers {
            assertFalse(store.state.connectionRequested)
            assertEquals(GatewayWsClient.Status.DISABLE, status.value)
            assertEquals(UnbindPhase.IN_PROGRESS, store.state.unbindPhase)
            delay(100)
            Result.success(Unit)
        }
        accept(GatewayIntent.Unbind)
        assertEquals(UnbindPhase.IN_PROGRESS, store.state.unbindPhase)
        tick(100)
        assertEquals(UnbindPhase.DONE, store.state.unbindPhase)
        assertEquals("current", activeUser.value)
        tick(1_899)
        assertEquals("current", activeUser.value)
        tick(1)
        assertNull(activeUser.value)
        assertEquals(UnbindPhase.NONE, store.state.unbindPhase)
        tick(3_000)
        assertEquals(UnbindPhase.NONE, store.state.unbindPhase)
    }

    @Test
    fun `local unbind completes despite returned network failure`() {
        coEvery { accounts.unbind(any()) } returns Result.failure(IllegalStateException("offline"))
        start()
        accept(GatewayIntent.Unbind)
        assertEquals(UnbindPhase.DONE, store.state.unbindPhase)
        tick(1_900)
        assertNull(activeUser.value)
        assertEquals(UnbindPhase.NONE, store.state.unbindPhase)
    }

    @Test
    fun `local unbind times out server call after three seconds then finishes locally`() {
        coEvery { accounts.unbind(any()) } coAnswers { awaitCancellation() }
        start()
        accept(GatewayIntent.Unbind)
        tick(2_999)
        assertEquals(UnbindPhase.IN_PROGRESS, store.state.unbindPhase)
        tick(1)
        assertEquals(UnbindPhase.DONE, store.state.unbindPhase)
        tick(1_900)
        assertNull(activeUser.value)
    }

    @Test
    fun `unbind without active account does nothing`() {
        activeUser.value = null
        start()
        accept(GatewayIntent.Unbind)
        coVerify(exactly = 0) { accounts.unbind(any()) }
        assertEquals(UnbindPhase.NONE, store.state.unbindPhase)
    }

    @Test
    fun `orphan drainage clears incoming retries outgoing and forgets only after empty`() {
        accountIds = setOf("current", "old")
        var empty = false
        coEvery { sms.isQueueEmpty("old") } coAnswers { empty }
        coEvery { sms.flush("old") } returns Result.failure(IllegalStateException("offline"))
        start()
        assertEquals(1, store.state.drainingSessionsCount)
        coVerifyOrder { sms.clearIncoming("old"); sms.isQueueEmpty("old"); sms.flush("old") }
        coVerify(exactly = 0) { accounts.forget(any()) }
        tick(5_000)
        coVerify(exactly = 2) { sms.flush("old") }
        empty = true
        tick(5_000)
        coVerify(exactly = 1) { accounts.forget("old") }
        coVerify(exactly = 0) { sms.clearIncoming("current") }
        assertEquals(0, store.state.drainingSessionsCount)
    }

    @Test
    fun `unauthorized orphan is forgotten without retrying`() {
        accountIds = setOf("old")
        coEvery { sms.isQueueEmpty("old") } returns false
        coEvery { sms.flush("old") } returns Result.failure(UnauthorizedException())
        start()
        tick(20_000)
        coVerify(exactly = 1) { sms.flush("old") }
        coVerify(exactly = 1) { accounts.forget("old") }
        assertEquals(0, store.state.drainingSessionsCount)
    }

    @Test
    fun `empty orphan is forgotten without flushing`() {
        accountIds = setOf("old")
        start()
        coVerify(exactly = 1) { sms.clearIncoming("old") }
        coVerify(exactly = 0) { sms.flush(any()) }
        coVerify(exactly = 1) { accounts.forget("old") }
    }

    @Test
    fun `drain workers are deduplicated and do not forget an account reactivated while draining`() {
        accountIds = setOf("old", "other", "current")
        var empty = false
        coEvery { sms.isQueueEmpty(any()) } coAnswers { empty }
        start()
        assertEquals(2, store.state.drainingSessionsCount)
        activeUser.value = "second"
        scheduler.runCurrent()
        assertEquals(3, store.state.drainingSessionsCount)
        coVerify(exactly = 1) { sms.clearIncoming("old") }
        activeUser.value = "old"
        scheduler.runCurrent()
        empty = true
        tick(5_000)
        coVerify(exactly = 0) { accounts.forget("old") }
        coVerify(exactly = 1) { accounts.forget("other") }
        assertEquals(0, store.state.drainingSessionsCount)
    }

    @Test
    fun `dispose cancels reconnect sync and drain workers`() {
        accountIds = setOf("old")
        coEvery { sms.isQueueEmpty("old") } returns false
        coEvery { ws.connect(any(), any(), any(), any(), any()) } throws IllegalStateException("offline")
        start()
        accept(GatewayIntent.StartConnection)
        store.dispose()
        tick(30_000)
        coVerify(exactly = 1) { ws.connect(any(), any(), any(), any(), any()) }
        coVerify(exactly = 1) { sms.flush("old") }
        coVerify(exactly = 0) { accounts.forget("old") }
    }
    @Test
    fun `stop during failed connection delay and immediate restart keeps a single reconnect loop`() {
        val attempts = mutableListOf<Long>()
        coEvery { ws.connect(any(), any(), any(), any(), any()) } coAnswers {
            attempts += scheduler.currentTime
            throw IllegalStateException("offline")
        }
        start()
        accept(GatewayIntent.StartConnection)
        tick(100)
        accept(GatewayIntent.StopConnection)
        accept(GatewayIntent.StartConnection)
        tick(200)
        assertEquals(listOf(0L, 300L), attempts)
        accept(GatewayIntent.StopConnection)
        tick(20_000)
        assertEquals(listOf(0L, 300L), attempts)
    }

    @Test
    fun `disconnect cancels in flight sync and reconnect starts a new worker`() {
        var cancelled = 0
        coEvery { sms.syncAll(any()) } coAnswers {
            try { awaitCancellation() } finally { cancelled++ }
        }
        start()
        status.value = GatewayWsClient.Status.CONNECTED
        scheduler.runCurrent()
        tick(2_000)
        status.value = GatewayWsClient.Status.DISABLE
        scheduler.runCurrent()
        assertEquals(1, cancelled)
        status.value = GatewayWsClient.Status.CONNECTED
        scheduler.runCurrent()
        tick(2_000)
        coVerify(exactly = 2) { sms.syncAll("current") }
        store.dispose()
        scheduler.runCurrent()
        assertEquals(2, cancelled)
    }

    @Test
    fun `cancelling local unbind resets notice without clearing the active account`() {
        coEvery { accounts.unbind(any()) } throws CancellationException("cancelled")
        start()
        accept(GatewayIntent.Unbind)
        assertEquals(UnbindPhase.NONE, store.state.unbindPhase)
        assertEquals("current", activeUser.value)
        assertFalse(store.state.connectionRequested)
    }

    @Test
    fun `server detach during local unbind does not show a second detached notice`() {
        coEvery { accounts.unbind(any()) } coAnswers {
            activeUser.value = null
            delay(100)
            Result.success(Unit)
        }
        start()
        accept(GatewayIntent.Unbind)
        assertEquals(UnbindPhase.IN_PROGRESS, store.state.unbindPhase)
        tick(100)
        assertEquals(UnbindPhase.DONE, store.state.unbindPhase)
        tick(1_900)
        assertEquals(UnbindPhase.NONE, store.state.unbindPhase)
    }

    @Test
    fun `stable connection resets accumulated retry delay`() {
        var attempts = 0
        coEvery { ws.connect(any(), any(), any(), any(), any()) } coAnswers {
            attempts++
            if (attempts <= 3) throw IllegalStateException("offline")
            status.value = GatewayWsClient.Status.CONNECTED
        }
        start()
        accept(GatewayIntent.StartConnection)
        tick(300)
        tick(300)
        tick(1_000)
        assertEquals(4, attempts)
        // Production uses Monotonic rather than coroutine time for this one threshold.
        Thread.sleep(5_100)
        status.value = GatewayWsClient.Status.DISABLE
        scheduler.runCurrent()
        tick(299)
        assertEquals(4, attempts)
        tick(1)
        assertEquals(5, attempts)
    }

}
