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
import io.github.superfive666.catanisland.ui.art.Vec3
import io.github.superfive666.catanisland.ui.art.castShadow

/** A road: a square-cut wooden bar in the seat's lacquer, lying along its edge. */
internal fun BoardPainter.road(edge: Int, color: Color) {
    val (va, vb) = geometry.edgeEnds[edge]
    val a = geometry.vertices[va]
    val b = geometry.vertices[vb]
    val along = (b - a).let { it / it.getDistance() }
    val mid = (a + b) / 2f
    val half = (b - a).getDistance() * (0.5f - ROAD_TRIM)
    piece(listOf(box(Vec3(mid.x, mid.y, 0f), along, half, ROAD_HALF, ROAD_HEIGHT)), color)
}

/**
 * A wooden house (a settlement), or a city: a tall gabled house with a lower gabled hall in front of it, both in the
 * seat's lacquer.
 */
internal fun BoardPainter.building(vertex: Int, color: Color, kind: BuildingKind) {
    val c = geometry.vertices.getOrNull(vertex) ?: return
    val blocks = if (kind == BuildingKind.CITY) {
        listOf(
            gabled(Vec3(c.x - 0.11f, c.y - 0.09f, 0f), SOUTH, 0.17f, 0.17f, 0.34f, 0.52f),
            gabled(Vec3(c.x + 0.09f, c.y + 0.11f, 0f), EAST, 0.26f, 0.15f, 0.18f, 0.33f),
        )
    } else {
        listOf(gabled(Vec3(c.x, c.y, 0f), SOUTH, 0.18f, 0.2f, 0.2f, 0.38f))
    }
    piece(blocks.map { it.foreshortened(c.y) }, color)
}

/** A convex wooden solid: its faces as world points (any winding). */
private class Block(val faces: List<List<Vec3>>) {
    val points: List<Vec3> = faces.flatten()
    val centre: Vec3 = points.reduce { acc, p -> acc + p } * (1f / points.size)

    /**
     * This block with its depth (north to south) shortened about [y], as a camera looking down at about 45 degrees
     * sees it. The island itself is drawn flat; without this a building would look as deep as it is wide, on top of
     * its height, and stand on the board like a slab.
     */
    fun foreshortened(y: Float): Block = Block(faces.map { f -> f.map { Vec3(it.x, y + (it.y - y) * DEPTH, it.z) } })
}

/** A box standing on the table at [base], [half] long along [along] (a unit table direction), [halfW] wide. */
private fun box(base: Vec3, along: Offset, half: Float, halfW: Float, height: Float): Block {
    val u = Vec3(along.x, along.y, 0f) * half
    val v = Vec3(-along.y, along.x, 0f) * halfW
    val bottom = listOf(base + u + v, base + u - v, base - u - v, base - u + v)
    val top = bottom.map { it + Vec3(0f, 0f, height) }
    return Block(
        listOf(top) + bottom.indices.map { i -> listOf(bottom[i], bottom[(i + 1) % 4], top[(i + 1) % 4], top[i]) },
    )
}

/**
 * A gabled house standing on the table at [base]: its ridge runs along [ridge] (a unit table direction), [half] long
 * each way, the walls [halfW] out to each side and [wall] high, the ridge [peak] high.
 */
private fun gabled(base: Vec3, ridge: Offset, half: Float, halfW: Float, wall: Float, peak: Float): Block {
    val u = Vec3(ridge.x, ridge.y, 0f) * half
    val v = Vec3(-ridge.y, ridge.x, 0f) * halfW
    val up = Vec3(0f, 0f, wall)
    val top = Vec3(0f, 0f, peak)
    val ends = listOf(base + u, base - u).map { e -> listOf(e + v, e - v, e - v + up, e + top, e + v + up) }
    val (f, b) = ends
    return Block(
        listOf(
            f,
            b,
            listOf(f[0], b[0], b[4], f[4]),
            listOf(f[1], b[1], b[2], f[2]),
            listOf(f[4], b[4], b[3], f[3]),
            listOf(f[2], b[2], b[3], f[3]),
        ),
    )
}

/**
 * Paints a piece made of [blocks] in lacquered wood of [color], under the island's camera and key light
 * ([BoardCamera]): first its shadow cast on the table and a dark contact line where it stands, then, back to front,
 * every face turned to the viewer, lit by how it faces the light (the roof slope toward the lamp bright, the south and
 * east walls in shade), with the wood's grain under the paint, a darker foot where light reaches less, the lacquer's
 * highlight on the faces that catch it and a lit arris along the edges.
 */
private fun BoardPainter.piece(blocks: List<Block>, color: Color) {
    val cast = union(blocks.map { b -> convexHull(b.points.map { BoardCamera.flat(BoardCamera.shadowOf(it)) }) })
    val foot = union(blocks.map { b -> convexHull(b.points.filter { it.z == 0f }.map(BoardCamera::flat)) })
    scope.castShadow(cast, Offset.Zero, 0.035f * unit, 0.42f)
    scope.castShadow(foot, Offset(0.006f, 0.01f) * unit, 0.014f * unit, 0.6f)
    val paint = lerp(color, PaintedWood, 0.1f)
    blocks.sortedBy { it.centre dot BoardCamera.View }.forEach { block ->
        block.faces
            .map { it to outward(it, block.centre) }
            .filter { (_, n) -> (n dot BoardCamera.View) > 0.02f }
            .forEach { (face, n) -> face(face, n, paint) }
    }
}

/** The world polygons [shapes] as one screen path (their union). */
private fun BoardPainter.union(shapes: List<List<Offset>>): Path =
    shapes.map { screenPath(it) }.reduce { acc, p -> Path().apply { op(acc, p, PathOperation.Union) } }

/** The unit normal of [face] (Newell's method), turned away from its block's [centre]. */
private fun outward(face: List<Vec3>, centre: Vec3): Vec3 {
    var n = Vec3(0f, 0f, 0f)
    face.indices.forEach { i ->
        val a = face[i]
        val b = face[(i + 1) % face.size]
        n += Vec3((a.y - b.y) * (a.z + b.z), (a.z - b.z) * (a.x + b.x), (a.x - b.x) * (a.y + b.y))
    }
    n = n.unit()
    val mid = face.reduce { acc, p -> acc + p } * (1f / face.size)
    return if ((n dot (mid - centre)) < 0f) n * -1f else n
}

private fun BoardPainter.face(face: List<Vec3>, n: Vec3, paint: Color) {
    val flat = face.map(BoardCamera::flat)
    val path = screenPath(flat)
    val lit = (n dot BoardCamera.Light).coerceAtLeast(0f)
    val tone = 0.34f + 0.56f * lit + 0.3f * (n dot BoardCamera.View)
    val shade = if (tone < 1f) lerp(paint, Color.Black, 1f - tone) else lerp(paint, Color.White, (tone - 1f) * 0.7f)
    scope.drawPath(path, shade)
    grain(flat)
    val high = face.maxBy { it.z }
    val low = face.minBy { it.z }
    // Walls darken toward the table (less light reaches their foot); tops fall off from the lit corner.
    val (from, to) = if (high.z - low.z > 0.01f) {
        at(BoardCamera.flat(high)) to at(BoardCamera.flat(low))
    } else {
        path.getBounds().let { Offset(it.left, it.top) to Offset(it.right, it.bottom) }
    }
    scope.drawPath(
        path,
        Brush.linearGradient(
            0f to Color.White.copy(alpha = 0.1f + 0.12f * lit),
            0.5f to Color.Transparent,
            1f to Color.Black.copy(alpha = 0.26f),
            start = from,
            end = to,
        ),
    )
    // Lacquer: the key light's reflection, strongest on the faces turned halfway between it and the viewer.
    val gloss = (n dot BoardCamera.Half).coerceAtLeast(0f).let { g -> (1..GLOSS).fold(1f) { acc, _ -> acc * g } }
    if (gloss > 0.02f) {
        val b = path.getBounds()
        scope.drawPath(
            path,
            Brush.radialGradient(
                listOf(Color.White.copy(alpha = 0.6f * gloss), Color.Transparent),
                center = Offset(b.left + b.width * 0.35f, b.top + b.height * 0.3f),
                radius = maxOf(b.width, b.height) * 0.75f,
            ),
        )
    }
    scope.drawPath(
        path,
        lerp(shade, Color.White, 0.4f).copy(alpha = 0.3f + 0.4f * lit),
        style = Stroke(0.011f * unit, join = StrokeJoin.Round),
    )
    scope.drawPath(path, lerp(shade, Color.Black, 0.5f).copy(alpha = 0.35f), style = Stroke(0.004f * unit))
}

/** Wood grain under the paint of a piece face (the walnut photo, grey and light, multiplied in). */
private fun BoardPainter.grain(points: List<Offset>) {
    val wood = art[ArtAsset.UI_WALNUT] ?: return
    textured(wood, points, points.first(), GRAIN_SPAN, filter = GrainTone, blendMode = BlendMode.Multiply)
}

/**
 * The robber: a large turned pawn in black-stained, polished wood (round base, bell body, collar, ball head) beside
 * the number. Lit from the top left like a lathe-turned solid, with a bright sheen down its lit flank and a pale rim
 * where the light wraps its edge, so it stands out on dark rock and forest alike; its shadow falls on the tile.
 */
internal fun BoardPainter.robber(hex: Int) {
    val c = geometry.hexCenters.getOrNull(hex) ?: return
    val base = c + ROBBER_AT
    val k = ROBBER_SCALE
    val foot = Size(0.36f * k * unit, 0.16f * k * unit)
    val footprint = Path().apply { addOval(Rect(at(base) - Offset(foot.width / 2, foot.height / 2), foot)) }
    scope.castShadow(footprint, Offset(0.22f, 0.05f) * k * unit, 0.07f * unit, 0.7f)
    scope.castShadow(footprint, Offset.Zero, 0.02f * unit, 0.6f)
    val outline = Path().apply {
        val left = ROBBER_PROFILE.map { (r, y) -> base + Offset(-r, y) * k }
        val right = ROBBER_PROFILE.reversed().map { (r, y) -> base + Offset(r, y) * k }
        (left + right).forEachIndexed { i, w ->
            val p = at(w)
            if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y)
        }
        close()
    }
    // A pale halo of lamplight behind it: the separation a photographer's rim light gives a dark figure.
    scope.castShadow(outline, Offset(-0.01f, -0.015f) * unit, 0.09f * unit, 0.85f, RobberRim)
    scope.castShadow(outline, Offset.Zero, 0.03f * unit, 0.6f, RobberRim)
    val l = at(base + Offset(-0.18f * k, 0f)).x
    val r = at(base + Offset(0.18f * k, 0f)).x
    val turned = Brush.horizontalGradient(
        0f to Color(0xFF2E2A33),
        0.2f to Color(0xFFA8A2B0),
        0.32f to Color(0xFF3A3640),
        0.55f to Color(0xFF121014),
        1f to Color(0xFF040305),
        startX = l,
        endX = r,
    )
    scope.drawPath(outline, turned)
    scope.drawPath(
        outline,
        Brush.linearGradient(
            0f to RobberRim.copy(alpha = 0.95f),
            0.45f to RobberRim.copy(alpha = 0.25f),
            0.7f to Color.Transparent,
            start = at(base + Offset(-0.2f, -0.6f) * k),
            end = at(base + Offset(0.2f, 0f) * k),
        ),
        style = Stroke(0.02f * unit, join = StrokeJoin.Round),
    )
    scope.drawOval(
        Color(0xFFCFC9D6).copy(alpha = 0.6f),
        at(base + Offset(-0.12f, -0.105f) * k),
        Size(0.24f * k * unit, 0.05f * k * unit),
        style = Stroke(0.01f * unit),
    )
    val head = base + Offset(0f, -0.56f) * k
    scope.drawCircle(
        Brush.radialGradient(
            listOf(Color(0xFFD8D2E0), Color(0xFF55505C), Color(0xFF0A090C)),
            center = at(head + Offset(-0.04f, -0.04f) * k),
            radius = 0.13f * k * unit,
        ),
        0.1f * k * unit,
        at(head),
    )
    scope.drawCircle(
        RobberRim.copy(alpha = 0.7f),
        0.1f * k * unit,
        at(head),
        style = Stroke(0.012f * unit),
    )
    scope.drawLine(
        Color.White.copy(alpha = 0.55f),
        at(base + Offset(-0.08f, -0.06f) * k),
        at(base + Offset(-0.045f, -0.36f) * k),
        0.02f * unit,
        StrokeCap.Round,
    )
    scope.drawCircle(Color.White.copy(alpha = 0.8f), 0.028f * unit, at(head + Offset(-0.04f, -0.04f) * k))
}

/** The robber's foot, from the tile's centre: left of the number disc, low enough that its head clears the stamp. */
private val ROBBER_AT = Offset(-0.56f, 0.4f)

/** The robber against the size its profile is written in: large enough to find at a glance. */
private const val ROBBER_SCALE = 1.45f

/** Warm lamplight wrapping the robber's edge. */
private val RobberRim = Color(0xFFFFF1D0)

private const val ROAD_HALF = 0.058f

private const val ROAD_HEIGHT = 0.075f

/** Share of an edge left clear at each end, so a road stops short of the buildings on its corners. */
private const val ROAD_TRIM = 0.17f

/** How much of a building's depth the camera sees (cos of its tilt). */
private const val DEPTH = 0.7f

/** Sharpness of the lacquer's highlight. */
private const val GLOSS = 12

private val SOUTH = Offset(0f, 1f)

private val EAST = Offset(1f, 0f)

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
