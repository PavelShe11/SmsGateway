package io.github.pavelshe11.smsagent.ui.theme

import androidx.compose.material3.darkColorScheme
import androidx.compose.ui.graphics.Color

/**
 * Палитра макета docs/design/SMS Gateway Agent v7.html (объект T) в ролях Material 3.
 *
 * Заполнены все роли: незаданная роль подтянула бы фиолетовый дефолт M3 в любой компонент,
 * который её читает. Контейнеры (`*Container`) — тон роли на ~16% поверх surface: так
 * тонирует сам макет (`${color}1A` и подобные).
 *
 * Макет плоский: всё приподнятое — `#181B1F` (карточки, нав-бар, шторки, диалоги, меню), поэтому
 * `surfaceContainerLow` / `surfaceContainer` / `surfaceContainerHigh` совпадают с `surface`, и
 * ModalBottomSheet, AlertDialog и NavigationBar берут нужный цвет по умолчанию. Отдельный
 * уровень — `surfaceContainerHighest` (surfaceHi макета): подложки полей, плитки, выбранное.
 */
internal val AppColorScheme = darkColorScheme(
    primary = Color(0xFFFF6400),              // accent: Switch, Checkbox, фокус поля, прогресс
    onPrimary = Color(0xFF0F1014),            // тёмный на оранжевом даёт 6.4:1, белый — 3:1
    primaryContainer = Color(0xFF3D271A),
    onPrimaryContainer = Color(0xFFFFB68A),
    inversePrimary = Color(0xFFCC5000),       // accentDim
    secondary = Color(0xFFE6E7EB),            // светлая CTA-кнопка макета (Btn primary)
    onSecondary = Color(0xFF0F1014),
    secondaryContainer = Color(0xFF33373F),   // индикатор нав-бара, выбранный сегмент
    onSecondaryContainer = Color(0xFFE6E7EB),
    tertiary = Color(0xFF5794F2),             // info: направление «входящие»
    onTertiary = Color(0xFF0F1014),
    tertiaryContainer = Color(0xFF222E41),
    onTertiaryContainer = Color(0xFFA9C9FF),
    background = Color(0xFF0F1014),           // bg: холст под карточками
    onBackground = Color(0xFFE6E7EB),
    surface = Color(0xFF181B1F),              // карточки, нав-бар, шторки
    onSurface = Color(0xFFE6E7EB),
    surfaceVariant = Color(0xFF23262D),
    onSurfaceVariant = Color(0xFFA0A4AF),     // text2
    // По умолчанию M3 берёт primary и подкрасил бы оранжевым любую поверхность с тональной
    // высотой; макет плоский, поэтому тинт совпадает с surface и ничего не меняет.
    surfaceTint = Color(0xFF181B1F),
    inverseSurface = Color(0xFFE6E7EB),
    inverseOnSurface = Color(0xFF0F1014),
    error = Color(0xFFF2495C),
    onError = Color(0xFF0F1014),
    errorContainer = Color(0xFF3B2229),
    onErrorContainer = Color(0xFFFFB3BA),
    outline = Color(0xFF3D424C),              // borderStr
    outlineVariant = Color(0xFF2C3038),       // border
    scrim = Color(0xFF000000),
    surfaceBright = Color(0xFF2C3038),
    surfaceContainerLowest = Color(0xFF0F1014),
    surfaceContainerLow = Color(0xFF181B1F),
    surfaceContainer = Color(0xFF181B1F),
    surfaceContainerHigh = Color(0xFF181B1F),
    surfaceContainerHighest = Color(0xFF23262D), // surfaceHi
    surfaceDim = Color(0xFF0F1014),
)

internal val AppExtendedColors = ExtendedColors(
    success = Color(0xFF3ECF6A),   // online
    warning = Color(0xFFF5B83B),   // pending
    offline = Color(0xFF4C525E),
)
