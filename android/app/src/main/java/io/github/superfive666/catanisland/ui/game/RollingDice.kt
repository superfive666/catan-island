package io.github.superfive666.catanisland.ui.game

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.size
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
 * Where the dice are thrown from, in die sizes from their slots: high and to the right, from the player's side of
 * the table, so they never sweep across the status banner on the left.
 */
private val THROW_FROM = Offset(0.8f, -2.6f)

private val DIE_SIZE = 40.dp

/**
 * The last roll as two ivory dice with the total. A new [rolledVersion] throws them: they drop from above the table,
 * tumble, bounce twice and settle on the server's values; the total fades in as they land. Pure decoration drawn
 * over the sea: no input is captured, the values on screen are always the server's, and the roll ends in
 * [ROLL_MS].
 */
@Composable
fun Dice(dice: List<Int>?, rolledVersion: Int?, modifier: Modifier = Modifier) {
    val progress = remember { Animatable(1f) }
    var thrown by remember { mutableStateOf<Int?>(null) }
    LaunchedEffect(rolledVersion) {
        if (rolledVersion == null) return@LaunchedEffect
        progress.snapTo(0f)
        thrown = rolledVersion
        progress.animateTo(1f, tween(ROLL_MS, easing = LinearEasing))
    }
    // The push that brings a roll is composed once before the effect above runs: hold the dice in the hand for that
    // frame, so the new faces never flash on the table before the throw.
    val roll = if (rolledVersion != null && rolledVersion != thrown) 0f else progress.value
    val ivory by rememberArt(ArtAsset.DICE_IVORY, with(LocalDensity.current) { (DIE_SIZE * 2).roundToPx() })
    val description = if (dice != null && dice.size == 2) {
        stringResource(R.string.game_dice_description, dice[0], dice[1])
    } else {
        stringResource(R.string.game_dice_none)
    }
    Row(
        modifier.testTag("dice").semantics { contentDescription = description },
        horizontalArrangement = Arrangement.spacedBy(10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (dice == null || dice.size != 2) return@Row
        val seed = rolledVersion ?: 0
        dice.forEachIndexed { i, value ->
            Canvas(Modifier.size(DIE_SIZE)) {
                val p = ((roll - i * SECOND_DIE_LAG) / (1f - SECOND_DIE_LAG)).coerceIn(0f, 1f)
                val frame = RollFrame.at(p)
                val yaw = yawOf(seed, i)
                val rotation = if (frame.spin == 0f) {
                    DiePose.rest(value, yaw)
                } else {
                    DiePose.tumbling(value, yaw, axisOf(seed, i), frame.spin)
                }
                val edge = size.width * 0.78f
                val start = THROW_FROM + Offset(-i * 0.3f, i * 0.4f)
                val at = center + start * (edge * frame.travel)
                drawDie(at, edge, rotation, frame.height, ivory)
            }
        }
        Text(
            dice.sum().toString(),
            style = raised(if (dice.sum() == SEVEN) MaterialInk.BrassLight else MaterialInk.Cream),
            fontFamily = CinzelFamily,
            fontWeight = FontWeight.Bold,
            fontSize = 24.sp,
            modifier = Modifier.alpha(
                ((roll - LANDED) / (1f - LANDED)).coerceIn(0f, 1f),
            ).testTag("dice_total"),
        )
    }
}

private const val SEVEN = 7
private const val LANDED = 0.75f

/** A die's resting turn on the table, varied per roll so the pair never looks stamped. */
private fun yawOf(seed: Int, die: Int): Float = (((seed * 37 + die * 101) % 41) - 20) / 100f

/** A tumbling axis per roll and die: end over end along the throw (down and to the left), with some twist. */
private fun axisOf(seed: Int, die: Int): Vec3 {
    val twist = (((seed * 53 + die * 29) % 21) - 10) / 20f
    return Vec3(0.75f, 0.65f + twist * 0.3f, twist).unit()
}
