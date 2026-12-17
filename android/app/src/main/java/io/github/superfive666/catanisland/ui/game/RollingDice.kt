package io.github.superfive666.catanisland.ui.game

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.ui.art.ArtAsset
import io.github.superfive666.catanisland.ui.art.DiePose
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.RollFrame
import io.github.superfive666.catanisland.ui.art.Vec3
import io.github.superfive666.catanisland.ui.art.drawDie
import io.github.superfive666.catanisland.ui.art.raised
import io.github.superfive666.catanisland.ui.art.rememberArt
import io.github.superfive666.catanisland.ui.theme.CinzelFamily

/** The whole roll, both dice landed: under the 1.5 s animation budget (WORKPACKAGES wp/android). */
const val ROLL_MS = 1_150

/** The second die leaves this share of the roll after the first, so they do not land in lockstep. */
private const val SECOND_DIE_LAG = 0.08f

/**
 * Where each die is thrown from, in die sizes from its slot: low on the player's (right) side of the sea, so the
 * pair tumbles up the open water beside the island and never crosses the status banner on the left. Set a little
 * right of the line it travels, because a die in the air rises toward the top left (the table's up, on screen).
 */
private val THROW_FROM = listOf(Offset(0.4f, 6.2f), Offset(-0.4f, 6.9f))

/** The resting cube's edge on screen. */
private val DIE_EDGE = 34.dp

/** Margin from the top-right corner of the sea to the dice slots. */
private val SLOT_MARGIN = 12.dp

/** Motion-trail copies behind a moving die, and the roll progress between them. */
private const val TRAIL = 4
private const val TRAIL_STEP = 0.022f

/**
 * The last roll as two ivory dice resting in the top-right corner of the sea, with the total below them. A new
 * [rolledVersion] throws them up the open water: they tumble end over end in perspective, leave a short motion trail,
 * hop twice with their shadows parting from them, and settle on the server's values; the total fades in as they
 * land. Drawn over the whole sea as pure decoration: nothing here takes input, the values on screen are always the
 * server's, and the roll ends in [ROLL_MS].
 */
@Composable
fun Dice(dice: List<Int>?, rolledVersion: Int?, modifier: Modifier = Modifier) {
    val progress = remember { Animatable(1f) }
    var thrown by remember { mutableStateOf<Int?>(null) }
    // Keyed on the latest roll, not the flash: when another event replaces the roll's flash mid-throw (a bot acts at
    // once), the version goes null, and restarting here would cancel the throw and leave the dice hanging in the air.
    LaunchedEffect(rolledVersion ?: thrown) {
        if (rolledVersion == null || rolledVersion == thrown) return@LaunchedEffect
        progress.snapTo(0f)
        thrown = rolledVersion
        progress.animateTo(1f, tween(ROLL_MS, easing = LinearEasing))
    }
    // The push that brings a roll is composed once before the effect above runs: hold the dice in the hand for that
    // frame, so the new faces never flash on the table before the throw.
    val roll = if (rolledVersion != null && rolledVersion != thrown) 0f else progress.value
    val ivory by rememberArt(ArtAsset.DICE_IVORY, with(LocalDensity.current) { (DIE_EDGE * 3).roundToPx() })
    val description = if (dice != null && dice.size == 2) {
        stringResource(R.string.game_dice_description, dice[0], dice[1])
    } else {
        stringResource(R.string.game_dice_none)
    }
    Box(modifier.testTag("dice").semantics { contentDescription = description }) {
        if (dice == null || dice.size != 2) return@Box
        val seed = rolledVersion ?: 0
        Canvas(Modifier.fillMaxSize()) {
            val edge = DIE_EDGE.toPx()
            val margin = SLOT_MARGIN.toPx()
            val slots = listOf(
                Offset(size.width - margin - edge * 2.4f, margin + edge * 0.8f),
                Offset(size.width - margin - edge * 0.95f, margin + edge * 1f),
            )
            dice.forEachIndexed { i, value ->
                fun progressOf(r: Float) = ((r - i * SECOND_DIE_LAG) / (1f - SECOND_DIE_LAG)).coerceIn(0f, 1f)
                val p = progressOf(roll)
                // The trail: earlier moments of the same throw, fading with age; none once the die is still.
                for (g in TRAIL downTo 1) {
                    val past = progressOf(roll - g * TRAIL_STEP)
                    if (p >= 1f || past >= p) continue
                    val alpha = 0.34f * (1f - g / (TRAIL + 1f))
                    val layer = Rect(Offset.Zero, size)
                    drawIntoCanvas { it.saveLayer(layer, Paint().apply { this.alpha = alpha }) }
                    dieAt(slots[i], edge, value, seed, i, past, ivory, shadow = false)
                    drawIntoCanvas { it.restore() }
                }
                dieAt(slots[i], edge, value, seed, i, p, ivory, shadow = true)
            }
        }
        Text(
            dice.sum().toString(),
            style = raised(if (dice.sum() == SEVEN) MaterialInk.BrassLight else MaterialInk.Cream),
            fontFamily = CinzelFamily,
            fontWeight = FontWeight.Bold,
            fontSize = 26.sp,
            modifier = Modifier
                .align(Alignment.TopEnd)
                .padding(top = SLOT_MARGIN + DIE_EDGE * 1.6f, end = SLOT_MARGIN + DIE_EDGE * 1.1f)
                .alpha(((roll - LANDED) / (1f - LANDED)).coerceIn(0f, 1f))
                .testTag("dice_total"),
        )
    }
}

/** Draws die [die] of a roll at progress [p]: on its way from the throw toward [slot], or resting there. */
private fun DrawScope.dieAt(
    slot: Offset,
    edge: Float,
    value: Int,
    seed: Int,
    die: Int,
    p: Float,
    ivory: ImageBitmap?,
    shadow: Boolean,
) {
    val frame = RollFrame.at(p)
    val yaw = yawOf(seed, die)
    val rotation = if (frame.spin == 0f) {
        DiePose.rest(value, yaw)
    } else {
        DiePose.tumbling(value, yaw, axisOf(seed, die), frame.spin)
    }
    // A slight curve: the die drifts sideways first, then runs straight into its slot.
    val from = THROW_FROM[die]
    val at = slot + Offset(from.x * frame.travel * frame.travel, from.y * frame.travel) * edge
    drawDie(at, edge, rotation, frame.height, ivory, shadow, yaw)
}

private const val SEVEN = 7
private const val LANDED = 0.75f

/** A die's resting turn on the table, varied per roll so the pair never looks stamped. */
private fun yawOf(seed: Int, die: Int): Float = (((seed * 37 + die * 101) % 41) - 20) / 100f

/** A tumbling axis per roll and die: end over end along the throw (up the sea), with some twist. */
private fun axisOf(seed: Int, die: Int): Vec3 {
    val twist = (((seed * 53 + die * 29) % 21) - 10) / 20f
    return Vec3(0.95f, 0.25f + twist * 0.3f, twist).unit()
}
