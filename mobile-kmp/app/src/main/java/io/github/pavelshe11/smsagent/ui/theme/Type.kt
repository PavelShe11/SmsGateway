package io.github.pavelshe11.smsagent.ui.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import io.github.pavelshe11.smsagent.R

val ManropeFamily = FontFamily(
    Font(R.font.manrope_regular,   FontWeight.W400),
    Font(R.font.manrope_medium,    FontWeight.W500),
    Font(R.font.manrope_semibold,  FontWeight.W600),
    Font(R.font.manrope_bold,      FontWeight.W700),
    Font(R.font.manrope_extrabold, FontWeight.W800),
)

// Макет просит W900, но у Manrope максимум W800 — как и в прежней версии приложения.
private fun style(size: Int, weight: FontWeight, line: Float, tracking: Float = 0f) = TextStyle(
    fontFamily = ManropeFamily,
    fontWeight = weight,
    fontSize = size.sp,
    lineHeight = line.sp,
    letterSpacing = tracking.em,
)

/** Шкала M3 с размерами макета; в комментариях — где стиль встречается. */
internal val AppTypography = Typography(
    displayLarge = style(44, FontWeight.W800, 40.5f, -0.045f),   // счётчик плитки очереди
    displayMedium = style(34, FontWeight.W800, 36f, -0.04f),     // счётчик в шапке шторки очереди
    displaySmall = style(28, FontWeight.W800, 30f, -0.03f),      // статус соединения
    headlineLarge = style(30, FontWeight.W800, 32f, -0.03f),     // «Подключить устройство»
    headlineMedium = style(26, FontWeight.W800, 28.6f, -0.03f),  // заголовок экрана (LargeTopAppBar)
    headlineSmall = style(25, FontWeight.W800, 27.5f, -0.03f),   // заголовок страницы разрешений
    titleLarge = style(20, FontWeight.W800, 26f, -0.02f),        // заголовок шторки, свёрнутый заголовок экрана
    titleMedium = style(16, FontWeight.W800, 22f, -0.01f),       // «Включена» / «Отключена»
    titleSmall = style(15, FontWeight.W800, 20f, -0.01f),        // заголовок диалога и карточки
    bodyLarge = style(14, FontWeight.W600, 20f),                 // значения в строках, номер телефона
    bodyMedium = style(13, FontWeight.W500, 20f),                // описания
    bodySmall = style(12, FontWeight.W500, 17.4f),               // подсказки под полями
    labelLarge = style(14, FontWeight.W700, 20f, -0.01f),        // текст кнопок
    labelMedium = style(12, FontWeight.W700, 16f),               // подписи нав-бара и сегментов
    labelSmall = style(11, FontWeight.W700, 16f, 0.06f),         // капс-метки секций
)
