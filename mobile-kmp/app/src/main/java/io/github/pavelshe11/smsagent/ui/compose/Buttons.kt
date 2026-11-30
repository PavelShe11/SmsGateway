package io.github.pavelshe11.smsagent.ui.compose

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.height
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp

// M3 зашивает форму кнопки (пилюля) в ButtonDefaults, а не берёт из MaterialTheme.shapes,
// поэтому радиус макета (10) и высоты 52 / 42 задаются здесь один раз, а не на каждом вызове.
private val ButtonHeight = 52.dp
private val CompactButtonHeight = 42.dp

/** Главная кнопка экрана: светлая заливка макета (Btn primary). */
@Composable
fun CtaButton(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    compact: Boolean = false,
    content: @Composable RowScope.() -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    Button(
        onClick = onClick,
        modifier = modifier.height(if (compact) CompactButtonHeight else ButtonHeight),
        enabled = enabled,
        shape = MaterialTheme.shapes.small,
        colors = ButtonDefaults.buttonColors(
            containerColor = colors.secondary,
            contentColor = colors.onSecondary,
            disabledContainerColor = colors.secondary.copy(alpha = 0.35f),
            disabledContentColor = colors.onSecondary.copy(alpha = 0.35f),
        ),
        content = content,
    )
}

/**
 * Контурная кнопка в цвете тона: акцент, ошибка или предупреждение (accentOutline /
 * dangerOutline макета). Нейтральный вариант с подложкой — [GhostButton].
 */
@Composable
fun ToneOutlinedButton(
    onClick: () -> Unit,
    tone: Color,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    compact: Boolean = false,
    borderColor: Color = tone,
    containerColor: Color = Color.Transparent,
    content: @Composable RowScope.() -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    OutlinedButton(
        onClick = onClick,
        modifier = modifier.height(if (compact) CompactButtonHeight else ButtonHeight),
        enabled = enabled,
        shape = MaterialTheme.shapes.small,
        border = BorderStroke(1.dp, if (enabled) borderColor else colors.onSurface.copy(alpha = 0.12f)),
        colors = ButtonDefaults.outlinedButtonColors(
            containerColor = containerColor,
            contentColor = tone,
            disabledContainerColor = containerColor,
        ),
        content = content,
    )
}

/** Вторичная кнопка макета (ghost): подложка surface, тонкая граница, светлый текст. */
@Composable
fun GhostButton(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    compact: Boolean = false,
    content: @Composable RowScope.() -> Unit,
) {
    val colors = MaterialTheme.colorScheme
    ToneOutlinedButton(
        onClick = onClick,
        tone = colors.onSurface,
        modifier = modifier,
        enabled = enabled,
        compact = compact,
        borderColor = colors.outlineVariant,
        containerColor = colors.surface,
        content = content,
    )
}
