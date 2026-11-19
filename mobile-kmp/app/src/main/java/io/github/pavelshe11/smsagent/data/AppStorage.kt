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

data class GatewaySnapshot(val activeUserId: String?, val connectionRequested: Boolean)

@Inject
class AppStorage(private val context: Context) {

    companion object {
        private val KEY_RISK_ACCEPTED = booleanPreferencesKey("risk_accepted")
        private val KEY_ACTIVE_USER_ID = stringPreferencesKey("active_user_id")
        private val KEY_CONNECTION_REQUESTED = booleanPreferencesKey("connection_requested")
    }

    val riskAccepted: Flow<Boolean> = context.dataStore.data.map { it[KEY_RISK_ACCEPTED] ?: false }.distinctUntilChanged()
    val gatewaySnapshot: Flow<GatewaySnapshot> = context.dataStore.data.map {
        it.toGatewaySnapshot()
    }.distinctUntilChanged()
    val activeUserId: Flow<String?> = gatewaySnapshot.map { it.activeUserId }.distinctUntilChanged()
    val connectionRequested: Flow<Boolean> = gatewaySnapshot.map { it.connectionRequested }.distinctUntilChanged()

    suspend fun saveRiskAccepted(value: Boolean) {
        context.dataStore.edit { it[KEY_RISK_ACCEPTED] = value }
    }

    suspend fun saveBound(userId: String) {
        context.dataStore.edit {
            it[KEY_ACTIVE_USER_ID] = userId
            it[KEY_CONNECTION_REQUESTED] = true
        }
    }

    suspend fun clearBound(expectedUserId: String, matchesSession: suspend () -> Boolean = { true }) {
        context.dataStore.edit {
            if (it[KEY_ACTIVE_USER_ID] == expectedUserId && matchesSession()) {
                it.remove(KEY_ACTIVE_USER_ID)
                it[KEY_CONNECTION_REQUESTED] = false
            }
        }
    }

    suspend fun saveConnectionRequested(value: Boolean) {
        context.dataStore.edit { it[KEY_CONNECTION_REQUESTED] = value }
    }

    internal suspend fun clearConnectionRequest(expected: GatewaySnapshot) {
        context.dataStore.edit {
            if (it.toGatewaySnapshot() == expected) it[KEY_CONNECTION_REQUESTED] = false
        }
    }

    private fun Preferences.toGatewaySnapshot() =
        GatewaySnapshot(this[KEY_ACTIVE_USER_ID], this[KEY_CONNECTION_REQUESTED] ?: false)
}
