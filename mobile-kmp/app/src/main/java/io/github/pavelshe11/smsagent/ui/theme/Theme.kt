package io.github.pavelshe11.smsagent.ui.theme

import androidx.compose.material3.ColorScheme
import androidx.compose.material3.LocalContentColor
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

/** Роли, которых нет в M3: статусы «успех» и «предупреждение», точка offline. */
@Immutable
class ExtendedColors(val success: Color, val warning: Color, val offline: Color)

private val LocalExtendedColors = staticCompositionLocalOf { AppExtendedColors }

val MaterialTheme.extendedColors: ExtendedColors
    @Composable @ReadOnlyComposable get() = LocalExtendedColors.current

/**
 * Третий уровень текста макета (text3): подсказки, id, возраст. Производный от
 * onSurfaceVariant, а не отдельный токен — M3 знает только два уровня.
 */
val ColorScheme.muted: Color get() = onSurfaceVariant.copy(alpha = 0.6f)

@Composable
fun SmsAgentTheme(content: @Composable () -> Unit) {
    CompositionLocalProvider(LocalExtendedColors provides AppExtendedColors) {
        MaterialTheme(colorScheme = AppColorScheme, typography = AppTypography, shapes = AppShapes) {
            // Вне Surface и Scaffold LocalContentColor по умолчанию чёрный: Text без явного цвета
            // (заголовок экрана привязки, иконки IconButton) был бы чёрным на тёмном фоне.
            CompositionLocalProvider(
                LocalContentColor provides MaterialTheme.colorScheme.onBackground,
                content = content,
            )
        }
    }
}
