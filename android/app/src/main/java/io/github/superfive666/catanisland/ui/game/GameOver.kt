package io.github.superfive666.catanisland.ui.game

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.scale
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.GameEndReason
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.ui.art.Material
import io.github.superfive666.catanisland.ui.art.MaterialInk
import io.github.superfive666.catanisland.ui.art.MaterialPanel
import io.github.superfive666.catanisland.ui.art.Scene
import io.github.superfive666.catanisland.ui.art.SceneBackdrop
import io.github.superfive666.catanisland.ui.art.engraved
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.game.board.IslandPalette
import io.github.superfive666.catanisland.ui.theme.CinzelFamily
import kotlin.math.cos
import kotlin.math.sin

/**
 * The results, landscape: standings on the left (every hand and VP card revealed at game over), the winner and
 * Home in the dock. Shown by the table at `game_over` and kept as its own screen after the room closes.
 * [winner] is the view's, or the `room.closed` result's; [reason] is known from the close only.
 */
@Composable
fun GameOverContent(view: GameView, winner: Int?, reason: GameEndReason?, onHome: () -> Unit) {
    val lines = standings(view, winner)
    SceneBackdrop(Scene.DUSK, Modifier.fillMaxSize().testTag("game_over")) {
        Row(Modifier.fillMaxSize().safeDrawingPadding()) {
            Column(
                Modifier.weight(1f).fillMaxHeight().verticalScroll(rememberScrollState()).padding(12.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                lines.forEach { StandingRow(view, it) }
            }
            MaterialPanel(
                Material.WALNUT,
                Modifier.width(236.dp).fillMaxHeight().padding(top = 10.dp, bottom = 10.dp, end = 10.dp),
                shape = RoundedCornerShape(14.dp),
                rim = true,
                shadow = 10.dp,
            ) {
                Column(
                    Modifier.fillMaxSize().padding(12.dp),
                    verticalArrangement = Arrangement.spacedBy(10.dp, Alignment.CenterVertically),
                    horizontalAlignment = Alignment.CenterHorizontally,
                ) {
                    WinnerBadge(view, winner)
                    if (reason == GameEndReason.ROUND_LIMIT) {
                        Text(
                            stringResource(R.string.results_round_limit),
                            style = MaterialTheme.typography.bodySmall,
                            textAlign = TextAlign.Center,
                        )
                    }
                    DockButton(stringResource(R.string.lobby_home), onHome, "results_home")
                }
            }
        }
    }
}

/** The winner's name with a small pop (the only celebration: short, and never in the way). */
@Composable
private fun WinnerBadge(view: GameView, winner: Int?) {
    val pop = remember { Animatable(0.6f) }
    LaunchedEffect(winner) { pop.animateTo(1f, spring(dampingRatio = Spring.DampingRatioMediumBouncy)) }
    val text = when (winner) {
        null -> stringResource(R.string.game_over_banner)
        view.you -> stringResource(R.string.results_you_win)
        else -> stringResource(R.string.status_winner, nameOf(view, winner))
    }
    Column(
        Modifier.scale(pop.value).semantics { liveRegion = LiveRegionMode.Polite },
        horizontalAlignment = Alignment.CenterHorizontally,
    ) {
        Medal()
        Text(
            text,
            style = TextStyle(
                color = Color(0xFFFFE2A0),
                shadow = Shadow(Color(0xFF2A1808), Offset(2f, 4f), 6f),
            ),
            fontFamily = CinzelFamily,
            fontWeight = FontWeight.Bold,
            fontSize = 30.sp,
            lineHeight = 34.sp,
            textAlign = TextAlign.Center,
            modifier = Modifier.testTag("results_winner"),
        )
    }
}

@Composable
private fun StandingRow(view: GameView, s: Standing) {
    MaterialPanel(
        Material.PARCHMENT,
        Modifier
            .fillMaxWidth()
            .then(if (s.winner) Modifier.border(2.dp, IslandPalette.Highlight, RoundedCornerShape(10.dp)) else Modifier)
            .testTag("results_seat_${s.seat}"),
        rim = s.winner,
        shadow = if (s.winner) 10.dp else 6.dp,
    ) {
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 5.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                "${s.rank}",
                style = engraved(if (s.winner) MaterialInk.BrassDark else MaterialInk.Ink),
                fontFamily = CinzelFamily,
                fontWeight = FontWeight.Bold,
                fontSize = 22.sp,
                modifier = Modifier.width(24.dp),
            )
            SeatToken(s.seat, 15.dp)
            Spacer(Modifier.width(6.dp))
            Column(Modifier.weight(1f)) {
                Text(
                    if (s.seat == view.you) stringResource(R.string.results_name_you, s.name) else s.name,
                    fontWeight = FontWeight.SemiBold,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis,
                )
                Text(
                    breakdown(s),
                    fontSize = 11.sp,
                    lineHeight = 13.sp,
                    modifier = Modifier.testTag("results_seat_${s.seat}_points"),
                )
                s.hand?.let { hand ->
                    CostChips(
                        Resources.map {
                            it to hand.count(it)
                        },
                        Modifier.testTag("results_seat_${s.seat}_hand"),
                        width = 20.dp,
                    )
                }
            }
            Text(
                stringResource(R.string.game_player_vp, s.vp),
                style = engraved(MaterialInk.Ink),
                fontFamily = CinzelFamily,
                fontWeight = FontWeight.Bold,
                fontSize = 18.sp,
                modifier = Modifier.testTag("results_seat_${s.seat}_vp"),
            )
        }
    }
}

/** A cast brass medallion on a red ribbon, over the winner's name. */
@Composable
private fun Medal() {
    Canvas(Modifier.size(width = 72.dp, height = 78.dp)) {
        val c = Offset(size.width / 2, size.height * 0.6f)
        val r = size.width * 0.36f
        val ribbon = Color(0xFF9C1C12)
        listOf(-1f, 1f).forEach { side ->
            val tail = Path().apply {
                moveTo(c.x + side * r * 0.15f, c.y)
                lineTo(c.x + side * r * 0.95f, 0f)
                lineTo(c.x + side * r * 0.35f, 0f)
                lineTo(c.x - side * r * 0.2f, c.y - r * 0.4f)
                close()
            }
            drawPath(tail, ribbon)
            drawPath(tail, Color.Black.copy(alpha = if (side > 0) 0.25f else 0f))
        }
        drawCircle(Color.Black.copy(alpha = 0.4f), r, c + Offset(r * 0.08f, r * 0.12f))
        drawCircle(
            Brush.radialGradient(
                listOf(MaterialInk.BrassLight, MaterialInk.BrassMid, MaterialInk.BrassDark),
                center = c - Offset(r * 0.4f, r * 0.45f),
                radius = r * 2f,
            ),
            r,
            c,
        )
        drawCircle(MaterialInk.BrassDark, r * 0.78f, c, style = Stroke(r * 0.06f))
        drawCircle(Color.White.copy(alpha = 0.35f), r * 0.82f, c - Offset(1.5f, 1.5f), style = Stroke(r * 0.03f))
        val star = Path().apply {
            for (i in 0 until STAR_POINTS * 2) {
                val a = Math.toRadians(-90.0 + i * 180.0 / STAR_POINTS)
                val rr = if (i % 2 == 0) r * 0.5f else r * 0.22f
                val p = c + Offset(cos(a).toFloat() * rr, sin(a).toFloat() * rr)
                if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y)
            }
            close()
        }
        drawPath(star, MaterialInk.BrassDark, style = Stroke(r * 0.05f))
        drawPath(
            star,
            Brush.linearGradient(
                listOf(MaterialInk.BrassLight, MaterialInk.BrassMid),
                c - Offset(r, r),
                c + Offset(r, r),
            ),
        )
    }
}

private const val STAR_POINTS = 5

@Composable
private fun breakdown(s: Standing): String = buildList {
    add(pluralStringResource(R.plurals.results_settlements, s.settlements, s.settlements))
    add(pluralStringResource(R.plurals.results_cities, s.cities, s.cities))
    if (s.longestRoute) add(stringResource(R.string.results_longest_route))
    if (s.largestArmy) add(stringResource(R.string.results_largest_army))
    s.vpCards?.let { add(pluralStringResource(R.plurals.results_vp_cards, it, it)) }
}.joinToString(" · ")
