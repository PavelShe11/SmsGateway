package io.github.pavelshe11.smsagent.screens.permissions

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.Settings

internal fun openBackgroundSettings(context: Context): Boolean {
    val intents = listOf(
        Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS).apply {
            data = Uri.fromParts("package", context.packageName, null)
        },
        Intent(Settings.ACTION_IGNORE_BATTERY_OPTIMIZATION_SETTINGS),
        context.appSettingsIntent(),
    )
    for (intent in intents) {
        if (tryOpenSettings(context, intent)) return true
    }
    return false
}

internal fun openAppDetails(context: Context): Boolean =
    tryOpenSettings(context, context.appSettingsIntent())

private fun tryOpenSettings(context: Context, intent: Intent): Boolean = try {
    context.startActivity(intent)
    true
} catch (_: ActivityNotFoundException) {
    false
} catch (_: SecurityException) {
    false
}
