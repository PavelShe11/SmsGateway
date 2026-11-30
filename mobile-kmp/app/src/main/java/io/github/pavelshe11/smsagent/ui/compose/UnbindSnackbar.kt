package io.github.pavelshe11.smsagent.ui.compose

import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.keyframes
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Snackbar
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.pavelshe11.smsagent.R
import io.github.pavelshe11.smsagent.store.UnbindPhase
import kotlin.math.PI
import kotlin.math.cos
import kotlin.math.sin

/**
 * Снекбар отвязки. Живёт на двух экранах, потому что отвязка бывает двух родов и
 * застаёт пользователя в разных местах: свою кнопку он нажимает в настройках
 * ([UnbindPhase.IN_PROGRESS] → [UnbindPhase.DONE]), а отвязку из веб-панели
 * ([UnbindPhase.DETACHED]) он видит уже на экране привязки — MainScreen к тому моменту
 * уносит навигация.
 *
 * @param visible ведёт хост: каждый экран показывает только свои фазы, иначе снекбар
 * перезапускал бы анимацию с нуля при смене экрана.
 */
@Composable
fun UnbindSnackbarHost(phase: UnbindPhase, visible: Boolean, modifier: Modifier = Modifier) {
    // Пока идёт exit-анимация, фаза снаружи уже NONE — без этого разорванная цепь
    // на прощание успевала смениться обратно на крутилку.
    var shown by remember { mutableStateOf(UnbindPhase.IN_PROGRESS) }
    if (visible) shown = phase
    AnimatedVisibility(
        visible = visible,
        enter = fadeIn() + slideInVertically { it },
        exit = fadeOut(),
        modifier = modifier,
    ) {
        UnbindSnackbar(shown)
    }
}

@Composable
private fun UnbindSnackbar(phase: UnbindPhase) {
    val colors = MaterialTheme.colorScheme
    // Отвязку из панели ждать не надо — она уже случилась, так что крутилки в этой фазе нет
    // и снекбар сразу открывается разрывом цепи.
    val isBroken = phase != UnbindPhase.IN_PROGRESS
    Snackbar(
        modifier = Modifier
            .padding(horizontal = 14.dp, vertical = 10.dp)
            .border(1.dp, colors.outlineVariant, MaterialTheme.shapes.large),
        shape = MaterialTheme.shapes.large,
        containerColor = colors.surfaceContainerHighest,
        contentColor = colors.onSurface,
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Box(
                // Подложка намеренно статична и нейтральна: анимировать её вместе с цепью
                // значит дублировать тайминги разрыва, а переключать быстрее — она сереет
                // раньше, чем цепь порвалась.
                modifier = Modifier.size(30.dp).clip(CircleShape).background(colors.onSurfaceVariant.copy(alpha = 0.12f)),
                contentAlignment = Alignment.Center,
            ) {
                AnimatedContent(
                    targetState = isBroken,
                    // Вход намеренно плоский: весь характер несёт сама анимация разрыва,
                    // а пружина поверх неё читалась бы как два разных движения подряд.
                    transitionSpec = { fadeIn(tween(90)).togetherWith(fadeOut(tween(90))) },
                    label = "unbind_icon",
                ) { broken ->
                    if (broken) {
                        ChainBreakIcon(size = 20.dp)
                    } else {
                        CircularProgressIndicator(Modifier.size(15.dp), strokeWidth = 2.dp)
                    }
                }
            }
            Spacer(Modifier.width(12.dp))
            Text(
                when (phase) {
                    UnbindPhase.IN_PROGRESS -> stringResource(R.string.unbind_in_progress)
                    UnbindPhase.DETACHED -> stringResource(R.string.unbind_detached)
                    else -> stringResource(R.string.unbind_done)
                },
                style = MaterialTheme.typography.bodyLarge,
            )
        }
    }
}

/**
 * Разрыв цепи: два полузвена стягиваются, щёлкают и расходятся с искрами.
 * Прогресс ведёт и расхождение, и цвет: живой акцент гаснет в инертный серый ровно по ходу расхождения.
 */
@Composable
private fun ChainBreakIcon(size: Dp) {
    val p = rememberChainBreakProgress()
    val accent = MaterialTheme.colorScheme.primary
    // Отвязка — не успех и не авария: цепь гаснет из живого акцента в инертный серый.
    val linkColor = lerp(accent, MaterialTheme.colorScheme.onSurfaceVariant, p.coerceIn(0f, 1f))
    // Искры живут только вокруг щелчка: вспыхивают на разрыве и гаснут к концу разлёта.
    val sparkAlpha = if (p <= 0.05f) 0f else (1f - (p - 0.1f) / 0.85f).coerceIn(0f, 1f)

    Canvas(modifier = Modifier.size(size)) {
        val s = this.size.minDimension / 20f
        drawChainLinks(p, linkColor, s)
        // Искры остаются акцентом: последняя вспышка живого цвета на щелчке,
        // дальше всё оседает в серый.
        if (sparkAlpha > 0f) drawSparks(p, accent.copy(alpha = sparkAlpha), s)
    }
}

/**
 * Прогресс разрыва 0 → 1. Ведёт [Animatable] с keyframes, а не animateFloatAsState: нужен именно
 * щелчок — сначала натяжение внутрь (отрицательный прогресс), потом рывок наружу с перелётом.
 */
@Composable
private fun rememberChainBreakProgress(): Float {
    val progress = remember { Animatable(0f) }
    LaunchedEffect(Unit) {
        progress.animateTo(
            targetValue = 1f,
            animationSpec = keyframes {
                durationMillis = 1370
                0f at 0
                0f at 650       // держим цепь целой — без этой паузы разрыв нечему противопоставить
                -0.2f at 860    // звенья стягиваются: натяжение перед разрывом
                1.12f at 1100   // щелчок с перелётом
                1f at 1370
            },
        )
    }
    return progress.value
}

/** Два полузвена; [s] — единица сетки 20×20, в которой нарисована иконка. */
private fun DrawScope.drawChainLinks(p: Float, color: Color, s: Float) {
    val cx = size.width / 2f
    val cy = size.height / 2f
    val r = 4.2f * s
    // Множитель подобран так, чтобы на перелёте (p = 1.12) внешний край звена вместе
    // с половиной штриха оставался внутри круга-подложки и не срезался его клипом.
    val half = (2.8f + 2.8f * p) * s
    val tilt = 12f * p                    // расходясь, звенья ещё и доворачиваются
    val stroke = Stroke(width = 2.2f * s, cap = StrokeCap.Round)
    // Размыкание идёт строго за разрывом: до щелчка это два замкнутых кольца, которые
    // перекрываются и читаются как цепь, и только расходясь они обзаводятся разрывами.
    val openness = p.coerceIn(0f, 1f)

    // Разрыв каждого кольца смотрит в сторону соседа: у левого вправо, у правого влево.
    val sweep = 360f - 84f * openness
    val mouth = (360f - sweep) / 2f
    rotate(-tilt, pivot = Offset(cx - half, cy)) {
        drawArc(
            color = color, startAngle = mouth, sweepAngle = sweep, useCenter = false,
            topLeft = Offset(cx - half - r, cy - r), size = Size(r * 2, r * 2), style = stroke,
        )
    }
    rotate(tilt, pivot = Offset(cx + half, cy)) {
        drawArc(
            color = color, startAngle = 180f + mouth, sweepAngle = sweep, useCenter = false,
            topLeft = Offset(cx + half - r, cy - r), size = Size(r * 2, r * 2), style = stroke,
        )
    }
}

/** Искры щелчка: лучи от центра, удлиняются по ходу разлёта; [s] — как в [drawChainLinks]. */
private fun DrawScope.drawSparks(p: Float, color: Color, s: Float) {
    val cx = size.width / 2f
    val cy = size.height / 2f
    val inner = 2.2f * s
    val len = (1.6f + 2.6f * p) * s
    listOf(-115f, -65f, 90f).forEach { deg ->
        val a = deg * PI.toFloat() / 180f
        val dx = cos(a)
        val dy = sin(a)
        drawLine(
            color = color,
            start = Offset(cx + dx * inner, cy + dy * inner),
            end = Offset(cx + dx * (inner + len), cy + dy * (inner + len)),
            strokeWidth = 1.6f * s,
            cap = StrokeCap.Round,
        )
    }
}
