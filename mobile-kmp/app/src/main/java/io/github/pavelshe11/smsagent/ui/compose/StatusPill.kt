package io.github.pavelshe11.smsagent.ui.compose

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.unit.dp

/**
 * Пассивная плашка статуса: точка и подпись в цвете тона на его же 10%-й подложке.
 * Компонента «просто метка» в M3 нет: Chip — это кнопка, Badge — счётчик.
 *
 * @param pulse точка мигает, пока статус не окончательный (в ожидании, получено).
 */
@Composable
fun StatusPill(
    label: String,
    tone: Color,
    modifier: Modifier = Modifier,
    pulse: Boolean = false,
    uppercase: Boolean = true,
) {
    // rememberInfiniteTransition тикает на каждый кадр, пока жив, — поэтому только под условием,
    // а значение читается в graphicsLayer: мигает отрисовка, а не рекомпозиция плашки.
    val pulseAlpha = if (pulse) {
        rememberInfiniteTransition(label = "pill_pulse").animateFloat(
            initialValue = 1f,
            targetValue = 0.25f,
            animationSpec = infiniteRepeatable(tween(1000, easing = LinearEasing), RepeatMode.Reverse),
            label = "pill_dot",
        )
    } else null
    Surface(modifier = modifier, shape = CircleShape, color = tone.copy(alpha = 0.10f)) {
        Row(
            modifier = Modifier.padding(start = 8.dp, end = 10.dp, top = 4.dp, bottom = 4.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Box(
                Modifier
                    .size(6.dp)
                    .graphicsLayer { alpha = pulseAlpha?.value ?: 1f }
                    .background(tone, CircleShape),
            )
            Text(
                text = if (uppercase) label.uppercase() else label,
                style = MaterialTheme.typography.labelSmall,
                color = tone,
            )
        }
    }
}

/** Врезка в цвете тона: 8%-я подложка и 25%-я граница (как `${color}12` + `${color}30` в макете). */
@Composable
fun ToneCallout(
    tone: Color,
    modifier: Modifier = Modifier,
    content: @Composable RowScope.() -> Unit,
) {
    Surface(
        modifier = modifier.fillMaxWidth(),
        shape = MaterialTheme.shapes.small,
        color = tone.copy(alpha = 0.08f),
        border = BorderStroke(1.dp, tone.copy(alpha = 0.25f)),
    ) {
        Row(
            modifier = Modifier.padding(12.dp),
            horizontalArrangement = Arrangement.spacedBy(9.dp),
            content = content,
        )
    }
}
