package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathOperation
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.lerp
import io.github.superfive666.catanisland.data.net.BuildingKind
import io.github.superfive666.catanisland.ui.art.ArtAsset
import io.github.superfive666.catanisland.ui.art.castShadow

/**
 * A road: a square-cut wooden bar painted in the seat's colour, lying on the board with its thickness showing
 * along the lower edges, wood grain under the lacquer and the key light's gloss along its top.
 */
internal fun BoardPainter.road(edge: Int, color: Color) {
    val (va, vb) = geometry.edgeEnds[edge]
    val a0 = geometry.vertices[va]
    val b0 = geometry.vertices[vb]
    val d = (b0 - a0) * 0.17f
    val a = a0 + d
    val b = b0 - d
    val along = (b - a).let { it / it.getDistance() }
    val across = Offset(-along.y, along.x) * ROAD_HALF
    val lift = Offset(0f, -ROAD_LIFT)
    val top = listOf(a + across + lift, b + across + lift, b - across + lift, a - across + lift)
    solid(top, Offset(0.02f, ROAD_LIFT + 0.02f), color, groundShadow = 0.08f)
}

/**
 * A painted wooden house (or city) as a solid block: every wall and roof edge facing away from the viewer is
 * extruded back toward the top right, shaded by which way it faces (roofs lit, right walls in shade); the front
 * face goes on top with a light-to-dark gradient, wood grain under the lacquer and a gloss from the top left.
 */
internal fun BoardPainter.building(vertex: Int, color: Color, kind: BuildingKind) {
    val c = geometry.vertices.getOrNull(vertex) ?: return
    val s = if (kind == BuildingKind.CITY) 0.34f else 0.27f
    val pts = (if (kind == BuildingKind.CITY) CITY else HOUSE).map { (x, y) -> c + Offset(x * s, y * s) }
    solid(pts, Offset(0.55f, -0.32f) * s, color, groundShadow = 0.13f)
}

/**
 * A solid piece: the [front] face (world points) extruded by [depth], all in lacquered wood of [color]. Faces
 * turned away from the viewer stay hidden; side faces are shaded by which way they face; every face gets the
 * same wood grain, and the front a gloss and a thin lit edge (no cartoon outline: edges are a darker shade of
 * the paint). [groundShadow] sets how far its shadow falls toward the bottom right.
 */
private fun BoardPainter.solid(front: List<Offset>, depth: Offset, color: Color, groundShadow: Float) {
    val frontPath = screenPath(front)
    val hull = Path().apply {
        op(frontPath, screenPath(front.map { it + depth }), PathOperation.Union)
    }
    scope.castShadow(hull, Offset(0.7f, 1f) * groundShadow * unit, 0.05f * unit, 0.6f)
    scope.castShadow(hull, Offset(0.01f, 0.02f) * unit, 0.015f * unit, 0.5f)
    val edge = lerp(color, Color.Black, 0.6f).copy(alpha = 0.85f)
    val paint = lerp(color, PaintedWood, 0.12f)
    val centroid = front.reduce { acc, p -> acc + p } / front.size.toFloat()
    front.indices.forEach { i ->
        val a = front[i]
        val b = front[(i + 1) % front.size]
        val e = b - a
        var n = Offset(e.y, -e.x).let { it / it.getDistance() }
        if ((((a + b) / 2f) - centroid).let { it.x * n.x + it.y * n.y } < 0) n = -n
        if (n.x * depth.x + n.y * depth.y <= 0f) return@forEach
        val quad = listOf(a, b, b + depth, a + depth)
        val face = screenPath(quad)
        // Up-facing (roof) faces catch the light; right- and down-facing ones fall into shade.
        val shade = when {
            n.y < -0.3f -> lerp(paint, Color.White, 0.1f)
            n.x > 0.3f -> lerp(paint, Color.Black, 0.42f)
            else -> lerp(paint, Color.Black, 0.3f)
        }
        scope.drawPath(face, shade)
        grain(quad)
        scope.drawPath(
            face,
            Brush.linearGradient(
                listOf(Color.White.copy(alpha = 0.16f), Color.Transparent, Color.Black.copy(alpha = 0.2f)),
                start = at(a),
                end = at(b + depth),
            ),
        )
        scope.drawPath(face, edge, style = Stroke(0.01f * unit, join = StrokeJoin.Round))
    }
    val bounds = frontPath.getBounds()
    scope.drawPath(
        frontPath,
        Brush.linearGradient(
            listOf(lerp(paint, Color.White, 0.3f), paint, lerp(paint, Color.Black, 0.32f)),
            start = Offset(bounds.left, bounds.top),
            end = Offset(bounds.right, bounds.bottom),
        ),
    )
    grain(front)
    // Lacquer: a soft sheen across the upper left and a bright rim where the edges turn to the light.
    scope.drawPath(
        frontPath,
        Brush.linearGradient(
            0f to Color.White.copy(alpha = 0.55f),
            0.3f to Color.White.copy(alpha = 0.12f),
            0.5f to Color.Transparent,
            start = Offset(bounds.left, bounds.top),
            end = Offset(bounds.right, bounds.bottom),
        ),
    )
    scope.drawPath(
        frontPath,
        Brush.linearGradient(
            0f to Color.White.copy(alpha = 0.75f),
            0.5f to Color.Transparent,
            start = Offset(bounds.left, bounds.top),
            end = Offset(bounds.right, bounds.bottom),
        ),
        style = Stroke(0.028f * unit, join = StrokeJoin.Round),
    )
    scope.drawPath(frontPath, edge, style = Stroke(0.01f * unit, join = StrokeJoin.Round))
}

/** Wood grain under the paint of a piece face (the walnut photo, grey and light, multiplied in). */
private fun BoardPainter.grain(points: List<Offset>) {
    val wood = art[ArtAsset.UI_WALNUT] ?: return
    textured(wood, points, points.first(), GRAIN_SPAN, filter = GrainTone, blendMode = BlendMode.Multiply)
}

/**
 * The robber: a turned pawn in dark stained wood (round base, bell body, collar, ball head) beside the number so
 * it stays readable, lit from the left like a lathe-turned solid, with its shadow on the tile.
 */
internal fun BoardPainter.robber(hex: Int) {
    val c = geometry.hexCenters.getOrNull(hex) ?: return
    val base = c + Offset(-0.52f, 0.3f)
    val shadow = Path().apply { addOval(Rect(at(base + Offset(0.06f, 0f)), 0.16f * unit)) }
    scope.castShadow(shadow, Offset(0.1f, 0.06f) * unit, 0.07f * unit, 0.6f)
    val outline = Path().apply {
        val left = ROBBER_PROFILE.map { (r, y) -> base + Offset(-r, y) }
        val right = ROBBER_PROFILE.reversed().map { (r, y) -> base + Offset(r, y) }
        (left + right).forEachIndexed { i, w ->
            val p = at(w)
            if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y)
        }
        close()
    }
    val l = at(base + Offset(-0.18f, 0f)).x
    val r = at(base + Offset(0.18f, 0f)).x
    val turned = Brush.horizontalGradient(
        0f to Color(0xFF4A4450),
        0.28f to Color(0xFF8C8693),
        0.5f to Color(0xFF3A3540),
        1f to Color(0xFF0E0C10),
        startX = l,
        endX = r,
    )
    scope.drawPath(outline, turned)
    scope.drawOval(
        Color(0xFF9A94A2).copy(alpha = 0.55f),
        at(base + Offset(-0.12f, -0.105f)),
        Size(0.24f * unit, 0.05f * unit),
        style = Stroke(0.008f * unit),
    )
    val head = base + Offset(0f, -0.56f)
    scope.drawCircle(
        Brush.radialGradient(
            listOf(Color(0xFFB0AAB8), Color(0xFF4A4450), Color(0xFF0E0C10)),
            center = at(head + Offset(-0.04f, -0.04f)),
            radius = 0.13f * unit,
        ),
        0.1f * unit,
        at(head),
    )
    scope.drawLine(
        Color.White.copy(alpha = 0.4f),
        at(base + Offset(-0.07f, -0.06f)),
        at(base + Offset(-0.04f, -0.36f)),
        0.014f * unit,
        StrokeCap.Round,
    )
    scope.drawCircle(Color.White.copy(alpha = 0.55f), 0.022f * unit, at(head + Offset(-0.04f, -0.04f)))
}

private const val ROAD_HALF = 0.068f

private const val ROAD_LIFT = 0.06f

/** World units one copy of the walnut photo spans on a piece: fine grain at piece scale. */
private const val GRAIN_SPAN = 2.4f

/** The robber's turned profile from the base up: (radius, height), world units, y up the screen. */
private val ROBBER_PROFILE = listOf(
    0.16f to 0f,
    0.165f to -0.04f,
    0.15f to -0.08f,
    0.11f to -0.1f,
    0.12f to -0.16f,
    0.112f to -0.24f,
    0.088f to -0.33f,
    0.058f to -0.4f,
    0.09f to -0.43f,
    0.09f to -0.455f,
    0.05f to -0.475f,
)

/** Bare wood the paint is thinned toward: real painted pieces are a little muted. */
private val PaintedWood = Color(0xFF8B6B4A)

/** Wood grain for the pieces: the walnut photo in grey, kept light, multiplied under the paint. */
private val GrainTone = ColorFilter.colorMatrix(
    ColorMatrix(
        floatArrayOf(
            0.42f, 0.8f, 0.16f, 0f, 30f,
            0.42f, 0.8f, 0.16f, 0f, 30f,
            0.42f, 0.8f, 0.16f, 0f, 30f,
            0f, 0f, 0f, 1f, 0f,
        ),
    ),
)

/** Outline points (unit box, y down) of a settlement: a house. */
private val HOUSE = listOf(-1f to 0.8f, 1f to 0.8f, 1f to -0.2f, 0f to -1f, -1f to -0.2f)

/** A city: a house with a wider hall on its right. */
private val CITY = listOf(
    -1f to 0.8f,
    1f to 0.8f,
    1f to -0.1f,
    0.2f to -0.1f,
    0.2f to -0.5f,
    -0.4f to -1f,
    -1f to -0.5f,
)
