package io.github.pavelshe11.mobile_kmp.data

import androidx.datastore.core.DataStoreFactory
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class AccountSettingsSerializerTest {
    @get:Rule
    val tempFolder = TemporaryFolder()

    @Test
    fun `settings default when file does not exist yet`() = runTest {
        val store = DataStoreFactory.create(AccountSettingsSerializer) { File(tempFolder.root, "missing.json") }

        assertEquals(AccountSettings(), store.data.first())
    }

    @Test
    fun `update persists to disk in the same format the serializer reads`() = runTest {
        val file = tempFolder.newFile("settings.json")
        val store = DataStoreFactory.create(AccountSettingsSerializer) { file }

        val updated = store.updateData { it.copy(deviceToken = "tok-1", panelUrl = "https://panel") }

        assertEquals("tok-1", updated.deviceToken)
        assertEquals("tok-1", store.data.first().deviceToken)

        // Файл не должен быть заблокирован вторым живым DataStore-инстансом на тот же путь —
        // читаем сырой JSON напрямую, тем же форматом, что и AccountSettingsSerializer.readFrom.
        val onDisk = Json { ignoreUnknownKeys = true }.decodeFromString(AccountSettings.serializer(), file.readText())
        assertEquals("tok-1", onDisk.deviceToken)
        assertEquals("https://panel", onDisk.panelUrl)
    }
}
