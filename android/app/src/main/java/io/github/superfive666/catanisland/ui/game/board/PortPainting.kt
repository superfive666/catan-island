package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import io.github.superfive666.catanisland.data.net.PortType
import io.github.superfive666.catanisland.ui.art.ArtAsset
import io.github.superfive666.catanisland.ui.art.Material
import io.github.superfive666.catanisland.ui.art.castShadow
import kotlin.math.atan2
import kotlin.math.roundToInt

/** A port's way out to sea from its coast edge: where the jetty starts, where its head is, and its direction. */
private fun BoardPainter.reach(anchor: PortAnchor): Triple<Offset, Offset, Offset> {
    val root = geometry.edgeMid(anchor.edge)
    val out = (anchor.at - root).let { it / it.getDistance() }
    // The deck starts under the tile's edge, so it always meets the sand whatever the shore does there.
    return Triple(root - out * 0.06f, anchor.at + out * 0.12f, out)
}

/** A port, part one: a plank jetty from the beach out into the sea on two pairs of piles. */
internal fun BoardPainter.jetty(anchor: PortAnchor) {
    val (start, head, out) = reach(anchor)
    jetty(start, head, out)
}

/**
 * A port, part two: at the jetty's head a pole flying a parchment pennant with the rate (3:1 or 2:1) and, for a
 * resource port, the resource's photo.
 */
internal fun BoardPainter.pennant(anchor: PortAnchor, type: PortType) {
    val (_, head, out) = reach(anchor)
    flag(head + Offset(0f, -0.02f), type, flyRight = out.x >= -0.2f)
}

/** The jetty from [from] to [to] along [out]: piles, the deck's sawn edge, then the planks across it. */
internal fun BoardPainter.jetty(from: Offset, to: Offset, out: Offset) {
    val side = Offset(-out.y, out.x) * (JETTY_WIDTH / 2)
    val deck = listOf(from + side, to + side, to - side, from - side)
    val deckPath = screenPath(deck)
    scope.castShadow(deckPath, Offset(0.06f, 0.09f) * unit, 0.05f * unit, 0.55f)
    listOf(0.45f, 0.95f).forEach { t ->
        val p = from + (to - from) * t
        listOf(1f, -1f).forEach { s -> pile(p + side * s * 0.85f) }
    }
    scope.drawPath(screenPath(deck.map { it + Offset(0f, JETTY_EDGE) }), Color(0xFF3E2A18))
    val planks = art[ArtAsset.PORT_PLANKS]
    if (planks != null) {
        val a = at(from)
        val b = at(to)
        val length = (b - a).getDistance()
        val width = JETTY_WIDTH * unit
        val degrees = Math.toDegrees(atan2((b - a).y, (b - a).x).toDouble()).toFloat()
        // In the jetty's own frame (x along it) the photo's vertical boards run across the deck, as on a pier.
        val srcH = (planks.height * width / length).roundToInt().coerceIn(1, planks.height)
        scope.withTransform({
            translate(a.x, a.y)
            rotate(degrees, Offset.Zero)
        }) {
            drawImage(
                planks,
                srcOffset = IntOffset.Zero,
                srcSize = IntSize(planks.width, srcH),
                dstOffset = IntOffset(0, (-width / 2).roundToInt()),
                dstSize = IntSize(length.roundToInt(), width.roundToInt()),
                colorFilter = PlankLift,
            )
        }
    } else {
        scope.drawPath(deckPath, IslandPalette.Pier)
    }
    scope.drawPath(
        deckPath,
        Brush.linearGradient(
            listOf(Color.White.copy(alpha = 0.18f), Color.Transparent, Color.Black.copy(alpha = 0.25f)),
            start = at(from - side),
            end = at(from + side),
        ),
    )
    scope.drawPath(deckPath, Color(0xFF2A1A0C).copy(alpha = 0.7f), style = Stroke(0.012f * unit))
}

/** A pile under the jetty: a dark post standing in the water with a ring of ripple around it. */
private fun BoardPainter.pile(p: Offset) {
    scope.drawOval(
        Foam.copy(alpha = 0.35f),
        at(p + Offset(-0.06f, JETTY_EDGE + 0.03f)),
        Size(0.12f * unit, 0.045f * unit),
        style = Stroke(0.01f * unit),
    )
    scope.drawRect(
        Color(0xFF2E1E10),
        at(p + Offset(-0.022f, 0f)),
        Size(0.044f * unit, (JETTY_EDGE + 0.05f) * unit),
    )
}

/**
 * A parchment pennant on a pole planted at [foot], flying away from the island ([flyRight]): a turned pole with
 * its shadow, the cloth with a soft wave and a swallowtail, then the rate in carved serif beside the resource's
 * photo and stamp (resource ports only).
 */
private fun BoardPainter.flag(foot: Offset, type: PortType, flyRight: Boolean) {
    val top = foot + Offset(0f, -POLE)
    val photo = art.port(type)
    val resource = BoardArt.portResource(type)
    val w = if (resource != null) FLAG_W_RESOURCE else FLAG_W
    val h = FLAG_H
    val dir = if (flyRight) 1f else -1f
    val near = top + Offset(0f, 0.02f)
    val far = near + Offset(dir * w, 0f)
    val bottomNear = near + Offset(0f, h)
    val bottomFar = far + Offset(0f, h)
    val wave = 0.035f
    val cloth = Path()
    at(near).let { cloth.moveTo(it.x, it.y) }
    curve(cloth, near + Offset(dir * w * 0.35f, -wave), near + Offset(dir * w * 0.65f, wave), far)
    at(far + Offset(-dir * 0.09f, h / 2)).let { cloth.lineTo(it.x, it.y) }
    at(bottomFar).let { cloth.lineTo(it.x, it.y) }
    curve(cloth, bottomFar + Offset(-dir * w * 0.35f, wave), bottomFar + Offset(-dir * w * 0.65f, -wave), bottomNear)
    cloth.close()
    scope.castShadow(cloth, Offset(0.07f, 0.12f) * unit, 0.05f * unit, 0.45f)
    // The pole: shadow on the water, then the turned wood lit from the left.
    scope.drawLine(
        Color.Black.copy(alpha = 0.3f),
        at(foot + Offset(0.04f, 0.02f)),
        at(top + Offset(0.16f, 0.26f)),
        0.03f * unit,
        StrokeCap.Round,
    )
    scope.drawLine(Color(0xFF3A2614), at(foot), at(top), 0.042f * unit, StrokeCap.Round)
    scope.drawLine(
        Color(0xFFB08458),
        at(foot + Offset(-0.008f, 0f)),
        at(top + Offset(-0.008f, 0f)),
        0.014f * unit,
        StrokeCap.Round,
    )
    scope.drawCircle(Brass, 0.032f * unit, at(top))
    val bounds = cloth.getBounds()
    val parchment = art[ArtAsset.UI_PARCHMENT]
    if (parchment != null) {
        scope.withTransform({ clipPath(cloth) }) {
            textured(parchment, listOf(near, far, bottomFar, bottomNear), near, 1.6f, filter = ParchmentTint)
        }
    }
    scope.drawPath(
        cloth,
        if (parchment != null) {
            Brush.horizontalGradient(
                listOf(Color.White.copy(alpha = 0.18f), Color.Transparent, Color(0xFF5A3A12).copy(alpha = 0.22f)),
                bounds.left,
                bounds.right,
            )
        } else {
            Brush.verticalGradient(listOf(Color(0xFFF8EACB), Color(0xFFE2C994)), bounds.top, bounds.bottom)
        },
    )
    scope.drawPath(cloth, Color(0xFF6E4A16), style = Stroke(0.014f * unit, join = StrokeJoin.Round))
    val label = if (type == PortType.GENERIC) "3:1" else "2:1"
    val mid = near + Offset(dir * w / 2, h / 2)
    if (resource != null) {
        val pc = mid + Offset(-0.25f, 0f)
        val r = 0.2f * unit
        photo?.let { img ->
            val clip = Path().apply { addOval(Rect(at(pc), r)) }
            scope.withTransform({ clipPath(clip) }) {
                val side = minOf(img.width, img.height)
                drawImage(
                    img,
                    srcOffset = IntOffset((img.width - side) / 2, (img.height - side) / 2),
                    srcSize = IntSize(side, side),
                    dstOffset = IntOffset((at(pc).x - r).roundToInt(), (at(pc).y - r).roundToInt()),
                    dstSize = IntSize((2 * r).roundToInt(), (2 * r).roundToInt()),
                )
            }
        } ?: scope.drawCircle(IslandPalette.resource(resource), r, at(pc))
        scope.drawCircle(Brass, r, at(pc), style = Stroke(0.02f * unit))
        engrave(label, mid + Offset(0.19f, -0.01f), FLAG_TEXT * unit, WoodInk)
    } else {
        engrave(label, mid + Offset(0f, -0.01f), FLAG_TEXT * unit, WoodInk)
    }
}

/** A cubic segment of [path] in world coordinates. */
private fun BoardPainter.curve(path: Path, c1: Offset, c2: Offset, end: Offset) {
    val a = at(c1)
    val b = at(c2)
    val e = at(end)
    path.cubicTo(a.x, a.y, b.x, b.y, e.x, e.y)
}

private const val JETTY_WIDTH = 0.34f

private const val JETTY_EDGE = 0.05f

private const val POLE = 0.62f

private const val FLAG_W = 0.66f

private const val FLAG_W_RESOURCE = 1f

private const val FLAG_H = 0.48f

private const val FLAG_TEXT = 0.32f

private val Brass = Color(0xFFC9963A)

/** The grey jetty boards warmed toward weathered oak. */
private val PlankLift = ColorFilter.lighting(Color(0xFFF0D4B0), Color(0xFF1A1008))

private val ParchmentTint = Material.PARCHMENT.tint
