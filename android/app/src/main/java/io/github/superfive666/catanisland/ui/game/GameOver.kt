package io.github.superfive666.catanisland.ui.game

import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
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
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.scale
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.ImageShader
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.ShaderBrush
import androidx.compose.ui.graphics.Shadow
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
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
import io.github.superfive666.catanisland.ui.art.captionShade
import io.github.superfive666.catanisland.ui.art.castShadow
import io.github.superfive666.catanisland.ui.art.engraved
import io.github.superfive666.catanisland.ui.art.raised
import io.github.superfive666.catanisland.ui.art.rememberMaterial
import io.github.superfive666.catanisland.ui.common.DockButton
import io.github.superfive666.catanisland.ui.theme.CinzelFamily
import kotlin.math.cos
import kotlin.math.sin

/**
 * The results, landscape: standings on the left (every hand and VP card revealed at game over), and on the right,
 * standing in the open dusk sky, a cast-brass medal, the winner's name in large brass letters and Home. Shown by the
 * table at `game_over` and kept as its own screen after the room closes. [winner] is the view's, or the
 * `room.closed` result's; [reason] is known from the close only.
 */
@Composable
fun GameOverContent(view: GameView, winner: Int?, reason: GameEndReason?, onHome: () -> Unit) {
    val lines = standings(view, winner)
    SceneBackdrop(Scene.DUSK, Modifier.fillMaxSize().testTag("game_over")) {
        Row(Modifier.fillMaxSize().safeDrawingPadding()) {
            Column(
                Modifier
                    .width(STANDINGS_WIDTH)
                    .fillMaxHeight()
                    .verticalScroll(rememberScrollState())
                    .padding(start = 12.dp, top = 10.dp, bottom = 10.dp),
                verticalArrangement = Arrangement.spacedBy(6.dp),
            ) {
                lines.forEach { StandingRow(view, it) }
            }
            Column(
                Modifier
                    .weight(1f)
                    .fillMaxHeight()
                    .drawBehind {
                        // Evening shade behind the medal, so the brass letters stand out against the pale sky.
                        drawRect(
                            Brush.radialGradient(
                                listOf(Color(0xFF2A1408).copy(alpha = 0.42f), Color.Transparent),
                                center = Offset(size.width / 2, size.height * 0.48f),
                                radius = size.minDimension * 0.62f,
                            ),
                        )
                    }
                    .padding(horizontal = 16.dp, vertical = 10.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp, Alignment.CenterVertically),
                horizontalAlignment = Alignment.CenterHorizontally,
            ) {
                WinnerBadge(view, winner)
                if (reason == GameEndReason.ROUND_LIMIT) {
                    Text(
                        stringResource(R.string.results_round_limit),
                        style = MaterialTheme.typography.bodySmall.merge(raised(MaterialInk.Cream)),
                        textAlign = TextAlign.Center,
                        modifier = Modifier.captionShade(),
                    )
                }
                Box(Modifier.width(220.dp)) {
                    DockButton(stringResource(R.string.lobby_home), onHome, "results_home")
                }
            }
        }
    }
}

private val STANDINGS_WIDTH = 440.dp

/** Polished brass as a text fill: a bright band near the top of the letters, deeper toward their feet. */
private val BrassLetters = Brush.verticalGradient(
    0f to Color(0xFFFFF0C0),
    0.35f to Color(0xFFF2C766),
    0.6f to Color(0xFFC08A30),
    0.85f to Color(0xFFE7B95A),
    1f to Color(0xFF9A6A24),
)

/** The medal, then the winner's name in large brass letters, then the verdict, with a small pop. */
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
        if (winner != null) {
            Text(
                nameOf(view, winner),
                style = TextStyle(
                    brush = BrassLetters,
                    shadow = Shadow(Color(0xFF1E0F04), Offset(2f, 4f), 10f),
                ),
                fontFamily = CinzelFamily,
                fontWeight = FontWeight.Bold,
                fontSize = 44.sp,
                lineHeight = 48.sp,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                textAlign = TextAlign.Center,
                modifier = Modifier.captionShade(0.6f).testTag("results_winner_name"),
            )
        }
        Text(
            text,
            style = raised(MaterialInk.Cream),
            fontFamily = CinzelFamily,
            fontWeight = FontWeight.Bold,
            fontSize = 20.sp,
            lineHeight = 26.sp,
            textAlign = TextAlign.Center,
            modifier = Modifier.padding(top = 4.dp).captionShade().testTag("results_winner"),
        )
    }
}

@Composable
private fun StandingRow(view: GameView, s: Standing) {
    MaterialPanel(
        Material.PARCHMENT,
        Modifier
            .fillMaxWidth()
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
                    maxLines = 2,
                    overflow = TextOverflow.Ellipsis,
                    modifier = Modifier.testTag("results_seat_${s.seat}_points"),
                )
            }
            // The hand beside the name rather than under it: four rows fit a landscape phone without scrolling.
            s.hand?.let { hand ->
                CostChips(
                    Resources.map {
                        it to hand.count(it)
                    },
                    Modifier.padding(horizontal = 6.dp).testTag("results_seat_${s.seat}_hand"),
                    width = 26.dp,
                )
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

/**
 * A cast medallion in the same polished brass as the buttons, hung from a silk ribbon on a brass ring: a reeded
 * rim with a bevel lit from the top left, a sunken field, and a raised laurel and a "I" struck into it.
 */
@Composable
private fun Medal() {
    val brass = rememberMaterial(Material.BRASS)
    val measurer = rememberTextMeasurer()
    Canvas(Modifier.size(width = 112.dp, height = 128.dp)) {
        val c = Offset(size.width / 2, size.height * 0.62f)
        val r = size.width * 0.38f
        ribbon(c, r)
        // The ring the ribbon passes through.
        val ring = c - Offset(0f, r * 1.08f)
        drawCircle(MaterialInk.BrassDark, r * 0.13f, ring, style = Stroke(r * 0.07f))
        drawCircle(MaterialInk.BrassLight, r * 0.13f, ring - Offset(1f, 1f), style = Stroke(r * 0.03f))
        val disc = Path().apply { addOval(Rect(c, r)) }
        castShadow(disc, Offset(r * 0.08f, r * 0.14f), r * 0.14f, 0.55f)
        drawMetal(disc, brass, c, r)
        // Reeding: fine ribs around the rim, lit on the upper left and in shade below.
        for (i in 0 until REEDS) {
            val a = (i * 2 * Math.PI / REEDS).toFloat()
            val dir = Offset(cos(a), sin(a))
            val lit = (-dir.x - dir.y) / 1.4142f
            drawLine(
                if (lit > 0) Color.White.copy(alpha = 0.18f + 0.3f * lit) else Color.Black.copy(alpha = -0.35f * lit),
                c + dir * (r * 0.9f),
                c + dir * (r * 0.99f),
                r * 0.022f,
            )
        }
        // The sunken field: dark lip on the lit side, bright lip on the far side.
        val field = r * 0.78f
        drawCircle(
            Brush.radialGradient(
                listOf(Color(0xFF7A5420).copy(alpha = 0.35f), Color.Transparent),
                center = c + Offset(field * 0.2f, field * 0.2f),
                radius = field * 1.2f,
            ),
            field,
            c,
        )
        drawArc(
            Color(0xFF4A3010).copy(alpha = 0.7f),
            150f,
            180f,
            false,
            topLeft = c - Offset(field, field),
            size = Size(field * 2, field * 2),
            style = Stroke(r * 0.05f),
        )
        drawArc(
            Color(0xFFFFF2C4).copy(alpha = 0.85f),
            -30f,
            180f,
            false,
            topLeft = c - Offset(field, field),
            size = Size(field * 2, field * 2),
            style = Stroke(r * 0.035f),
        )
        laurel(c, field * 0.82f, r)
        struck(measurer, MEDAL_NUMERAL, c - Offset(0f, r * 0.04f), r * 0.7f)
        // The key light's highlight on the polished face.
        drawCircle(
            Brush.radialGradient(
                listOf(Color.White.copy(alpha = 0.5f), Color.Transparent),
                center = c - Offset(r * 0.42f, r * 0.45f),
                radius = r * 0.55f,
            ),
            r,
            c,
        )
    }
}

private const val REEDS = 72

/** Brass on [path] (a disc of radius [r] at [c]): metal gradient, the brass photo for grain, a bevelled edge. */
private fun DrawScope.drawMetal(path: Path, texture: ImageBitmap?, c: Offset, r: Float) {
    drawPath(
        path,
        Brush.linearGradient(
            0f to Color(0xFFFFEDB0),
            0.3f to Color(0xFFE6B654),
            0.62f to Color(0xFFB07A2A),
            0.85f to Color(0xFFD8A448),
            1f to Color(0xFF8A5E1E),
            start = c - Offset(r, r),
            end = c + Offset(r, r),
        ),
    )
    if (texture != null) {
        drawPath(
            path,
            ShaderBrush(ImageShader(texture, TileMode.Repeated, TileMode.Repeated)),
            alpha = 0.22f,
            blendMode = BlendMode.Multiply,
        )
    }
    drawCircle(
        Brush.linearGradient(
            listOf(Color.White.copy(alpha = 0.7f), Color.Transparent, Color(0xFF3A240A).copy(alpha = 0.7f)),
            start = c - Offset(r, r),
            end = c + Offset(r, r),
        ),
        r * 0.985f,
        c,
        style = Stroke(r * 0.04f),
    )
}

/** Two silk tails in the deep red of a prize ribbon, each folded once (one half in shade) with a stitched edge. */
private fun DrawScope.ribbon(c: Offset, r: Float) {
    val silk = Color(0xFF8E1A14)
    listOf(-1f, 1f).forEach { side ->
        val tail = Path().apply {
            moveTo(c.x + side * r * 0.08f, c.y - r * 1.05f)
            lineTo(c.x + side * r * 0.95f, 0f)
            lineTo(c.x + side * r * 0.42f, 0f)
            lineTo(c.x - side * r * 0.32f, c.y - r * 1.05f)
            close()
        }
        castShadow(tail, Offset(r * 0.05f, r * 0.08f), r * 0.08f, 0.4f)
        val b = tail.getBounds()
        drawPath(
            tail,
            Brush.horizontalGradient(
                listOf(
                    lerp(silk, Color.White, 0.18f),
                    silk,
                    lerp(silk, Color.Black, if (side > 0) 0.45f else 0.25f),
                ),
                b.left,
                b.right,
            ),
        )
        drawPath(tail, Color(0xFFE8B850).copy(alpha = 0.55f), style = Stroke(r * 0.025f))
    }
}

/** A raised laurel around the lower half of the field: pairs of leaves along an arc, each lit on its upper edge. */
private fun DrawScope.laurel(c: Offset, radius: Float, r: Float) {
    listOf(-1f, 1f).forEach { side ->
        for (i in 0 until LEAVES) {
            val a = Math.toRadians(100.0 + side * (18.0 + i * 15.0)).toFloat()
            val p = c + Offset(cos(a), sin(a)) * radius
            val leaf = Path().apply { addOval(Rect(p - Offset(r * 0.05f, r * 0.1f), p + Offset(r * 0.05f, r * 0.1f))) }
            rotate(Math.toDegrees(a.toDouble()).toFloat() + 90f + side * 25f, p) {
                drawPath(leaf, Color(0xFF6E4A16).copy(alpha = 0.6f), style = Stroke(r * 0.02f))
                drawPath(
                    leaf,
                    Brush.linearGradient(
                        listOf(Color(0xFFFFE6A0), Color(0xFFB8832E)),
                        p - Offset(r * 0.05f, r * 0.1f),
                        p + Offset(r * 0.05f, r * 0.1f),
                    ),
                )
            }
        }
    }
}

private const val LEAVES = 5

private const val MEDAL_NUMERAL = "I" // i18n-exempt: a Roman numeral struck into the medal, art rather than text

/** [value] struck into the brass: a dark cut below and right, the raised letter lit from the top left. */
private fun DrawScope.struck(measurer: TextMeasurer, value: String, center: Offset, sizePx: Float) {
    fun draw(color: Color, shift: Offset) {
        val layout = measurer.measure(
            value,
            TextStyle(color = color, fontSize = sizePx.toSp(), fontFamily = CinzelFamily, fontWeight = FontWeight.Bold),
        )
        drawText(layout, topLeft = center + shift - Offset(layout.size.width / 2f, layout.size.height / 2f))
    }
    draw(Color(0xFF4A3010).copy(alpha = 0.75f), Offset(sizePx * 0.04f, sizePx * 0.05f))
    draw(Color(0xFFFFF0C0), Offset(-sizePx * 0.02f, -sizePx * 0.02f))
    draw(Color(0xFFD9A644), Offset.Zero)
}

@Composable
private fun breakdown(s: Standing): String = buildList {
    add(pluralStringResource(R.plurals.results_settlements, s.settlements, s.settlements))
    add(pluralStringResource(R.plurals.results_cities, s.cities, s.cities))
    if (s.longestRoute) add(stringResource(R.string.results_longest_route))
    if (s.largestArmy) add(stringResource(R.string.results_largest_army))
    s.vpCards?.let { add(pluralStringResource(R.plurals.results_vp_cards, it, it)) }
}.joinToString(" · ")
