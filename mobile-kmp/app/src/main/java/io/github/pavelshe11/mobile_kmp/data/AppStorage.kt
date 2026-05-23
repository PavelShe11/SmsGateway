package io.github.pavelshe11.mobile_kmp.data

import android.content.Context
import androidx.datastore.core.DataStore
import dev.zacsweers.metro.Inject
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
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
    }

    val serverUrl: Flow<String?>      = context.dataStore.data.map { it[KEY_SERVER_URL] }.distinctUntilChanged()
    val deviceToken: Flow<String?>    = context.dataStore.data.map { it[KEY_DEVICE_TOKEN] }.distinctUntilChanged()
    val deviceName: Flow<String?>     = context.dataStore.data.map { it[KEY_DEVICE_NAME] }.distinctUntilChanged()
    val deviceId: Flow<String?>       = context.dataStore.data.map { it[KEY_DEVICE_ID] }.distinctUntilChanged()
    val shortDeviceId: Flow<String?>  = context.dataStore.data.map { it[KEY_SHORT_DEVICE_ID] }.distinctUntilChanged()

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

    suspend fun clearDevice() {
        context.dataStore.edit {
            it.remove(KEY_DEVICE_TOKEN)
            it.remove(KEY_DEVICE_NAME)
            it.remove(KEY_DEVICE_ID)
            it.remove(KEY_SHORT_DEVICE_ID)
        }
    }
}
