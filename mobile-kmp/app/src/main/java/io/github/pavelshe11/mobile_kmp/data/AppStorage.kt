package io.github.pavelshe11.mobile_kmp.data

import android.content.Context
import androidx.datastore.core.DataStore
import dev.zacsweers.metro.Inject
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.intPreferencesKey
import androidx.datastore.preferences.core.longPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map

private val Context.dataStore: DataStore<Preferences> by preferencesDataStore(name = "app_prefs")

@Inject
class AppStorage(private val context: Context) {

    companion object {
        private val KEY_SERVER_URL      = stringPreferencesKey("server_url")
        private val KEY_DEVICE_TOKEN    = stringPreferencesKey("device_token")
        private val KEY_DEVICE_NAME     = stringPreferencesKey("device_name")
        private val KEY_DEVICE_ID       = stringPreferencesKey("device_id")
        private val KEY_SHORT_DEVICE_ID = stringPreferencesKey("short_device_id")
        private val KEY_PANEL_URL       = stringPreferencesKey("panel_url")
        private val KEY_SENDING_ENABLED = booleanPreferencesKey("sending_enabled")
        private val KEY_CONNECTION_REQUESTED = booleanPreferencesKey("connection_requested")
        private val KEY_QUEUE_CAPACITY = intPreferencesKey("queue_capacity")
        private val KEY_SEND_DELAY_MS  = longPreferencesKey("send_delay_ms")
        private val KEY_RISK_ACCEPTED  = booleanPreferencesKey("risk_accepted")
    }

    val serverUrl: Flow<String?>      = context.dataStore.data.map { it[KEY_SERVER_URL] }.distinctUntilChanged()
    val deviceToken: Flow<String?>    = context.dataStore.data.map { it[KEY_DEVICE_TOKEN] }.distinctUntilChanged()
    val deviceName: Flow<String?>     = context.dataStore.data.map { it[KEY_DEVICE_NAME] }.distinctUntilChanged()
    val deviceId: Flow<String?>       = context.dataStore.data.map { it[KEY_DEVICE_ID] }.distinctUntilChanged()
    val shortDeviceId: Flow<String?>  = context.dataStore.data.map { it[KEY_SHORT_DEVICE_ID] }.distinctUntilChanged()
    val panelUrl: Flow<String?>       = context.dataStore.data.map { it[KEY_PANEL_URL] }.distinctUntilChanged()
    val isSendingEnabled: Flow<Boolean> = context.dataStore.data
        .map { it[KEY_SENDING_ENABLED] ?: true }
        .distinctUntilChanged()
    val connectionRequested: Flow<Boolean> = context.dataStore.data
        .map { it[KEY_CONNECTION_REQUESTED] ?: false }
        .distinctUntilChanged()
    val queueCapacity: Flow<Int>  = context.dataStore.data.map { it[KEY_QUEUE_CAPACITY] ?: 0 }.distinctUntilChanged()
    val sendDelayMs: Flow<Long>   = context.dataStore.data.map { it[KEY_SEND_DELAY_MS] ?: 0L }.distinctUntilChanged()
    val riskAccepted: Flow<Boolean> = context.dataStore.data.map { it[KEY_RISK_ACCEPTED] ?: false }.distinctUntilChanged()

    suspend fun saveServerUrl(url: String) {
        context.dataStore.edit { it[KEY_SERVER_URL] = url }
    }

    suspend fun saveDeviceToken(token: String) {
        context.dataStore.edit { it[KEY_DEVICE_TOKEN] = token }
    }

    suspend fun saveDeviceName(name: String) {
        context.dataStore.edit { it[KEY_DEVICE_NAME] = name }
    }

    suspend fun saveDeviceId(id: String) {
        context.dataStore.edit { it[KEY_DEVICE_ID] = id }
    }

    suspend fun saveShortDeviceId(id: String) {
        context.dataStore.edit { it[KEY_SHORT_DEVICE_ID] = id }
    }

    suspend fun savePanelUrl(url: String) {
        context.dataStore.edit { it[KEY_PANEL_URL] = url }
    }

    suspend fun saveSendingEnabled(enabled: Boolean) {
        context.dataStore.edit { it[KEY_SENDING_ENABLED] = enabled }
    }

    suspend fun saveConnectionRequested(value: Boolean) {
        context.dataStore.edit { it[KEY_CONNECTION_REQUESTED] = value }
    }

    suspend fun saveQueueCapacity(value: Int) {
        context.dataStore.edit { it[KEY_QUEUE_CAPACITY] = value }
    }

    suspend fun saveSendDelayMs(value: Long) {
        context.dataStore.edit { it[KEY_SEND_DELAY_MS] = value }
    }

    suspend fun saveRiskAccepted(value: Boolean) {
        context.dataStore.edit { it[KEY_RISK_ACCEPTED] = value }
    }

    suspend fun clearDevice() {
        context.dataStore.edit {
            it.remove(KEY_DEVICE_TOKEN)
            it.remove(KEY_DEVICE_NAME)
            it.remove(KEY_DEVICE_ID)
            it.remove(KEY_SHORT_DEVICE_ID)
        }
    }
}
