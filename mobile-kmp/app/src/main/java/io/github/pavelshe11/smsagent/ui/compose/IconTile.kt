package io.github.pavelshe11.smsagent.ui.compose

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.unit.dp

/**
 * Плитка с иконкой из макета. Малая (36) — слева в строке списка; крупная (56) — над
 * заголовком на экране привязки и страницах разрешений.
 */
@Composable
fun IconTile(
    icon: ImageVector,
    tint: Color,
    modifier: Modifier = Modifier,
    large: Boolean = false,
) {
    val colors = MaterialTheme.colorScheme
    Surface(
        modifier = modifier.size(if (large) 56.dp else 36.dp),
        shape = if (large) MaterialTheme.shapes.large else MaterialTheme.shapes.extraSmall,
        color = if (large) colors.surface else colors.surfaceContainerHighest,
        border = if (large) BorderStroke(1.dp, colors.outlineVariant) else null,
    ) {
        Box(contentAlignment = Alignment.Center) {
            Icon(
                imageVector = icon,
                contentDescription = null,
                tint = tint,
                modifier = Modifier.size(if (large) 26.dp else 18.dp),
            )
        }
    }
}
