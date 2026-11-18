package io.github.pavelshe11.smsagent.ui.compose

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.layout
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.ui.theme.muted

// Геометрия сворачивающейся шапки из макета (CollapsingScreen, режим inline), в dp.
private val HeaderSpace = 100.dp                 // место под шапку в начале прокрутки (SPACER)
private val BarHeight = 48.dp                    // высота бара в свёрнутом виде (BAR_H)
private val CollapseRange = HeaderSpace - BarHeight  // прокрутка, за которую шапка сворачивается (RANGE)
private val TitleTop = 52.dp
private val EyebrowTop = 33.dp
private val TitleStart = 22.dp
private val PrefixGap = 9.dp                     // отступ «агент ·» от заголовка
private const val EndScale = 0.6f

/**
 * Экран вкладки с сворачивающейся шапкой по макету: при прокрутке заголовок уезжает в центр
 * бара и сжимается до 0.6, подпись «агент» над ним гаснет, а слева от заголовка проступает
 * «агент ·» — получается «агент · Заголовок».
 *
 * Шапку рисуем сами, а не берём `LargeTopAppBar`: тот перекрёстно гасит две копии заголовка
 * (развёрнутую и свёрнутую, слева) и не умеет ни ехать в центр, ни держать подпись в одной
 * строке с заголовком. Всё остальное — цвета, шрифты, разделитель — берётся из темы M3.
 */
@Composable
fun AgentScreen(
    eyebrow: String,
    title: String,
    modifier: Modifier = Modifier,
    spacing: Dp = 10.dp,
    content: @Composable ColumnScope.() -> Unit,
) {
    val scroll = rememberScrollState()
    val rangePx = with(LocalDensity.current) { CollapseRange.toPx() }
    // Прогресс p (0..1) читается только внутри graphicsLayer, то есть в фазе отрисовки:
    // прокрутка не вызывает рекомпозицию.
    val progress = { (scroll.value / rangePx).coerceIn(0f, 1f) }

    Box(modifier = modifier.fillMaxSize().background(MaterialTheme.colorScheme.background)) {
        // Окно прокрутки начинается под статус-баром: уезжающее содержимое не лезет под него.
        Column(modifier = Modifier.fillMaxSize().statusBarsPadding().verticalScroll(scroll)) {
            Spacer(Modifier.height(HeaderSpace))
            Column(
                modifier = Modifier.padding(start = 18.dp, end = 18.dp, bottom = 28.dp),
                verticalArrangement = Arrangement.spacedBy(spacing),
                content = content,
            )
        }
        CollapsingHeader(eyebrow = eyebrow, title = title, progress = progress)
    }
}

/** Сглаживание `e` из макета: p·p·(3 − 2p). */
private fun smooth(p: Float) = p * p * (3f - 2f * p)

@Composable
private fun CollapsingHeader(eyebrow: String, title: String, progress: () -> Float) {
    val colors = MaterialTheme.colorScheme
    var containerWidth by remember { mutableIntStateOf(0) }
    var titleWidth by remember { mutableIntStateOf(0) }
    var titleHeight by remember { mutableIntStateOf(0) }
    var prefixWidth by remember { mutableIntStateOf(0) }

    Box(modifier = Modifier.fillMaxSize().onSizeChanged { containerWidth = it.width }) {
        // Подложка бара: уходит под статус-бар, выезжает сверху и проступает вместе с e.
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .graphicsLayer {
                    val e = smooth(progress())
                    alpha = e
                    translationY = (1f - e) * -12.dp.toPx()
                }
                .background(colors.background)
                .statusBarsPadding()
                .height(BarHeight)
                .clearAndSetSemantics {},
        ) {
            HorizontalDivider(modifier = Modifier.align(Alignment.BottomCenter))
        }

        Box(modifier = Modifier.fillMaxSize().statusBarsPadding()) {
            // Подпись над заголовком: гаснет за первые ~40% прокрутки и чуть уезжает вверх.
            Text(
                text = eyebrow,
                style = MaterialTheme.typography.labelSmall,
                fontStyle = FontStyle.Italic,
                fontWeight = FontWeight.W500,
                letterSpacing = 0.04.em,
                lineHeight = 13.sp,
                color = colors.onSurfaceVariant,
                modifier = Modifier
                    .padding(start = TitleStart, top = EyebrowTop)
                    .graphicsLayer {
                        val p = progress()
                        alpha = (1f - p * 2.6f).coerceAtLeast(0f)
                        translationY = -smooth(p) * 8.dp.toPx()
                    }
                    .clearAndSetSemantics {},
            )

            // Заголовок едет из левого верхнего угла в центр бара. Центр считаем так, чтобы
            // в свёрнутом виде по центру стояла пара «агент ·» + заголовок, а не один заголовок.
            Row(
                modifier = Modifier
                    .padding(start = TitleStart, top = TitleTop)
                    .onSizeChanged {
                        titleWidth = it.width
                        titleHeight = it.height
                    }
                    .graphicsLayer {
                        val e = smooth(progress())
                        val scale = 1f - (1f - EndScale) * e
                        val startCenter = TitleStart.toPx() + titleWidth / 2f
                        val prefixShift = (prefixWidth + PrefixGap.toPx()) * EndScale / 2f
                        val endCenter = containerWidth / 2f + prefixShift
                        val endTop = (BarHeight.toPx() - titleHeight * EndScale) / 2f
                        translationX = e * (endCenter - startCenter)
                        translationY = e * (endTop - TitleTop.toPx())
                        scaleX = scale
                        scaleY = scale
                        transformOrigin = TransformOrigin(0.5f, 0f)
                    },
                verticalAlignment = Alignment.CenterVertically,
            ) {
                // «агент ·» стоит слева от заголовка и места в строке не занимает (ширина 0):
                // заголовок остаётся на своём месте, а пара центрируется сдвигом выше.
                Text(
                    text = stringResource(R.string.agent_heading_prefix, eyebrow),
                    style = MaterialTheme.typography.bodyLarge,
                    fontSize = 15.sp,
                    fontStyle = FontStyle.Italic,
                    fontWeight = FontWeight.W500,
                    letterSpacing = 0.04.em,
                    color = colors.muted,
                    maxLines = 1,
                    modifier = Modifier
                        .layout { measurable, constraints ->
                            val placeable = measurable.measure(constraints.copy(minWidth = 0, minHeight = 0))
                            layout(0, placeable.height) { placeable.place(-placeable.width - PrefixGap.roundToPx(), 0) }
                        }
                        .onSizeChanged { prefixWidth = it.width }
                        .graphicsLayer { alpha = ((smooth(progress()) - 0.5f) / 0.5f).coerceAtLeast(0f) }
                        .clearAndSetSemantics {},
                )
                Text(
                    text = title,
                    style = MaterialTheme.typography.headlineMedium,
                    color = colors.onSurface,
                    maxLines = 1,
                    modifier = Modifier.semantics { heading() },
                )
            }
        }
    }
}
