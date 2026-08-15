package io.github.pavelshe11.smsagent.data

import android.content.Context
import androidx.datastore.core.DataStore
import dev.zacsweers.metro.Inject
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.datastore.preferences.preferencesDataStore
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map

private val Context.dataStore: DataStore<Preferences> by preferencesDataStore(name = "app_prefs")

@Inject
class AppStorage(private val context: Context) {

    companion object {
        private val KEY_RISK_ACCEPTED = booleanPreferencesKey("risk_accepted")
        private val KEY_ACTIVE_USER_ID = stringPreferencesKey("active_user_id")
        private val KEY_CONNECTION_REQUESTED = booleanPreferencesKey("connection_requested")
    }

    val riskAccepted: Flow<Boolean> = context.dataStore.data.map { it[KEY_RISK_ACCEPTED] ?: false }.distinctUntilChanged()
    val activeUserId: Flow<String?> = context.dataStore.data.map { it[KEY_ACTIVE_USER_ID] }.distinctUntilChanged()
    val connectionRequested: Flow<Boolean> = context.dataStore.data.map { it[KEY_CONNECTION_REQUESTED] ?: false }.distinctUntilChanged()

    suspend fun saveRiskAccepted(value: Boolean) {
        context.dataStore.edit { it[KEY_RISK_ACCEPTED] = value }
    }

    suspend fun saveBound(userId: String) {
        context.dataStore.edit {
            it[KEY_ACTIVE_USER_ID] = userId
            it[KEY_CONNECTION_REQUESTED] = true
        }
    }

    suspend fun saveActiveUserId(userId: String?) {
        context.dataStore.edit {
            if (userId == null) it.remove(KEY_ACTIVE_USER_ID) else it[KEY_ACTIVE_USER_ID] = userId
        }
    }

    suspend fun saveConnectionRequested(value: Boolean) {
        context.dataStore.edit { it[KEY_CONNECTION_REQUESTED] = value }
    }
}
