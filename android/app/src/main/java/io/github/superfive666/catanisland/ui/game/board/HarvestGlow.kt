package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke

/**
 * The tiles a roll paid out on ([hexes]), lit while the production show runs: [intensity] is read when drawn (0..1),
 * so only the overlay redraws each frame, never the island under it.
 */
class HexGlow(val hexes: Set<Int>, val intensity: () -> Float)

/**
 * Draws [glow] over the island: a warm wash on each paying tile's top face and a gilt rim with a soft halo. Light
 * enough that the number token, the pieces and the robber stay readable through it.
 */
internal fun DrawScope.harvestGlow(geometry: BoardGeometry, projection: BoardProjection, glow: HexGlow) {
    val a = glow.intensity().coerceIn(0f, 1f)
    if (a <= 0f) return
    val unit = projection.scale
    glow.hexes.forEach { hex ->
        val centre = geometry.hexCenters.getOrNull(hex) ?: return@forEach
        val corners = geometry.hexCorners[hex].map { centre + (geometry.vertices[it] - centre) * INSET }
        val path = Path().apply {
            corners.forEachIndexed { i, w ->
                val p = projection.toScreen(w)
                if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y)
            }
            close()
        }
        drawPath(path, Wash.copy(alpha = WASH_ALPHA * a))
        drawPath(path, Halo.copy(alpha = HALO_ALPHA * a), style = Stroke(HALO_WIDTH * unit, join = StrokeJoin.Round))
        drawPath(path, Rim.copy(alpha = a), style = Stroke(RIM_WIDTH * unit, join = StrokeJoin.Round))
        // The token's own disc gets a ring too, so the eye goes from the dice to the number that paid.
        drawCircle(
            Rim.copy(alpha = a),
            TOKEN_RING * unit,
            projection.toScreen(centre + Offset(0f, TOKEN_DROP)),
            style = Stroke(RIM_WIDTH * unit),
        )
    }
}

private const val INSET = 0.9f
private const val WASH_ALPHA = 0.22f
private const val HALO_ALPHA = 0.45f
private const val HALO_WIDTH = 0.16f
private const val RIM_WIDTH = 0.05f

/** Just outside the number token (BoardPainter: radius 0.33, drawn 0.06 below the tile centre). */
private const val TOKEN_RING = 0.43f
private const val TOKEN_DROP = 0.06f

private val Wash = Color(0xFFFFE7A3)
private val Halo = Color(0xFFFFC94A)
private val Rim = Color(0xFFFFF4C8)
