package io.github.pavelshe11.mobile_kmp.data

import androidx.datastore.core.Serializer
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.io.InputStream
import java.io.OutputStream

@Serializable
data class AccountSettings(
    val deviceToken: String = "",
    val deviceId: String = "",
    val deviceName: String = "",
    val shortDeviceId: String = "",
    val serverUrl: String = "",
    val panelUrl: String = "",
    val queueCapacity: Int = 0,
    val isSendingEnabled: Boolean = true,
)

object AccountSettingsSerializer : Serializer<AccountSettings> {
    private val json = Json { ignoreUnknownKeys = true }

    override val defaultValue = AccountSettings()

    override suspend fun readFrom(input: InputStream): AccountSettings =
        runCatching { json.decodeFromString(AccountSettings.serializer(), input.readBytes().decodeToString()) }
            .getOrDefault(defaultValue)

    override suspend fun writeTo(t: AccountSettings, output: OutputStream) {
        withContext(Dispatchers.IO) {
            output.write(json.encodeToString(AccountSettings.serializer(), t).encodeToByteArray())
        }
    }
}
