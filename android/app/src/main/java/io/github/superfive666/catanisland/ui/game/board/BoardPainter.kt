package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.RoundRect
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.ImageShader
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.ShaderBrush
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import io.github.superfive666.catanisland.data.net.BoardState
import io.github.superfive666.catanisland.data.net.BuildingKind
import io.github.superfive666.catanisland.data.net.PortType
import io.github.superfive666.catanisland.data.net.Terrain
import io.github.superfive666.catanisland.ui.art.ArtAsset
import io.github.superfive666.catanisland.ui.art.castShadow
import io.github.superfive666.catanisland.ui.game.Pick
import io.github.superfive666.catanisland.ui.game.Target
import io.github.superfive666.catanisland.ui.theme.CinzelFamily
import kotlin.math.abs
import kotlin.math.roundToInt

/**
 * Draws one frame of the island as a miniature on the table (research/05 §3.1-3.5): textured tiles with cut sides
 * and one soft shadow toward the bottom right (the key light is top-left), a lagoon and beach around the coast,
 * wooden number discs with engraved serif numbers, plank jetties with parchment flags, and painted wooden pieces.
 * Every size is in world units (one hex radius) times the projection scale, so the art zooms as a whole. Any
 * texture still decoding falls back to flat colour.
 */
internal class BoardPainter(
    private val scope: DrawScope,
    private val geometry: BoardGeometry,
    private val projection: BoardProjection,
    private val measurer: TextMeasurer,
    private val art: BoardArt,
) {
    private val unit = projection.scale
    private val shaders = HashMap<ImageBitmap, ShaderBrush>()

    private fun at(world: Offset) = projection.toScreen(world)

    fun paint(board: BoardState, pick: Pick, selected: Target?) {
        val order = geometry.hexCenters.indices.sortedWith(
            compareBy({
                geometry.hexCenters[it].y
            }, { geometry.hexCenters[it].x }),
        )
        islandShadow()
        lagoon()
        board.ports.forEachIndexed { slot, type -> geometry.ports.getOrNull(slot)?.let { port(it, type) } }
        beach()
        order.forEach { tile(it, board.terrain.getOrElse(it) { Terrain.UNKNOWN }, it == board.robberHex) }
        order.forEach { hex ->
            val c = geometry.hexCenters[hex]
            glyph(board.terrain.getOrElse(hex) { Terrain.UNKNOWN }, c + Offset(0f, -0.55f))
            val token = board.tokens.getOrElse(hex) { 0 }
            if (token != 0) token(c + Offset(0f, 0.06f), token)
        }
        if (pick is Pick.RobberHexes) pick.victims.keys.forEach { hexTarget(it, selected == Target.Hex(it)) }
        robber(board.robberHex)
        if (pick is Pick.Edges) pick.ids.forEach { edgeTarget(it, selected == Target.Edge(it)) }
        board.roads.forEach { road(it.edge, IslandPalette.seat(it.seat)) }
        board.buildings.forEach { building(it.vertex, IslandPalette.seat(it.seat), it.kind) }
        if (pick is Pick.Vertices) pick.ids.forEach { vertexTarget(it, selected == Target.Vertex(it)) }
    }

    // ---- geometry helpers ----

    private fun corners(hex: Int, inflate: Float): List<Offset> {
        val c = geometry.hexCenters[hex]
        return geometry.hexCorners[hex].map { c + (geometry.vertices[it] - c) * inflate }
    }

    /** The tile's top face and its cut sides seen from the front: the corners SE, S, SW pushed down. */
    private fun prism(hex: Int, inflate: Float): List<Offset> {
        val top = corners(hex, inflate)
        val drop = Offset(0f, THICKNESS)
        return listOf(top[0], top[1], top[2] + drop, top[3] + drop, top[4] + drop, top[5])
    }

    private fun screenPath(points: List<Offset>, into: Path = Path()): Path = into.apply {
        points.forEachIndexed { i, w ->
            val p = at(w)
            if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y)
        }
        close()
    }

    private fun brush(image: ImageBitmap) =
        shaders.getOrPut(image) { ShaderBrush(ImageShader(image, TileMode.Repeated, TileMode.Repeated)) }

    /**
     * Fills the world polygon [points] with [image] tiled every [worldPerImage] world units from [anchor], so the
     * texture is fixed to the island and scales with the zoom. Drawn in the image's own pixel space under one
     * transform: no per-frame shader matrices.
     */
    private fun textured(
        image: ImageBitmap,
        points: List<Offset>,
        anchor: Offset,
        worldPerImage: Float,
        filter: ColorFilter? = null,
        alpha: Float = 1f,
    ) = texturedUnion(image, listOf(points), anchor, worldPerImage, filter, alpha)

    /** [textured] for several polygons filled as one shape (their union, so translucent fills never double). */
    private fun texturedUnion(
        image: ImageBitmap,
        polygons: List<List<Offset>>,
        anchor: Offset,
        worldPerImage: Float,
        filter: ColorFilter? = null,
        alpha: Float = 1f,
    ) {
        val k = image.width / worldPerImage
        val local = Path().apply {
            polygons.forEach { points ->
                points.forEachIndexed { i, w ->
                    val p = (w - anchor) * k
                    if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y)
                }
                close()
            }
        }
        val origin = at(anchor)
        val s = unit / k
        scope.withTransform({
            translate(origin.x, origin.y)
            scale(s, s, Offset.Zero)
        }) { drawPath(local, brush(image), alpha = alpha, colorFilter = filter) }
    }

    // ---- island ----

    private fun islandShadow() {
        val path = Path()
        geometry.hexCenters.indices.forEach { screenPath(prism(it, 1.02f), path) }
        scope.castShadow(path, Offset(0.13f, 0.18f) * unit, 0.2f * unit, SHADOW_ALPHA)
    }

    /** Shallow water ringing the coast: clear water over pebbles, its edge melting into the open sea. */
    private fun lagoon() {
        val glow = Path()
        geometry.hexCenters.indices.forEach { screenPath(corners(it, LAGOON + 0.1f), glow) }
        scope.castShadow(glow, Offset.Zero, 0.3f * unit, LAGOON_GLOW, Lagoon)
        val shallow = art[ArtAsset.SEA_SHALLOW] ?: return
        texturedUnion(
            shallow,
            geometry.hexCenters.indices.map {
                corners(it, LAGOON)
            },
            Offset.Zero,
            LAGOON_TILE,
            alpha = 0.4f,
        )
    }

    /** The sand plate the tiles sit on: shows as a light seam between them and a beach along the coast. */
    private fun beach() {
        val sand = art.terrain(Terrain.DESERT)
        val plates = geometry.hexCenters.indices.map { prism(it, BEACH) }
        if (sand != null) {
            texturedUnion(sand, plates, Offset.Zero, 2.4f, filter = SandLift)
        } else {
            val path = Path()
            plates.forEach { screenPath(it, path) }
            scope.drawPath(path, Color(0xFFE9D7A8))
        }
    }

    private fun tile(hex: Int, terrain: Terrain, robbed: Boolean) {
        val c = geometry.hexCenters[hex]
        val texture = art.terrain(terrain)
        // Each tile shows a different part of its (seamless) texture, so two forests never look stamped.
        val anchor = c - Offset(1f, 1f) + Offset((hex * 0.37f) % 1f, (hex * 0.61f) % 1f)
        val side = prism(hex, TILE)
        val top = corners(hex, TILE)
        if (texture != null) {
            textured(texture, side, anchor, TILE_SPAN, filter = SideShade)
            textured(texture, top, anchor, TILE_SPAN)
        } else {
            scope.drawPath(screenPath(side), lerp(IslandPalette.terrain(terrain), Color.Black, 0.4f))
            scope.drawPath(screenPath(top), IslandPalette.terrain(terrain))
        }
        val topPath = screenPath(top)
        val sidePath = screenPath(side)
        val bounds = sidePath.getBounds()
        // The cut sides darken toward the table; the top face catches the light along its upper-left edges.
        scope.drawPath(
            sidePath,
            Brush.verticalGradient(
                0.6f to Color.Transparent,
                1f to Color.Black.copy(alpha = 0.35f),
                startY = bounds.top,
                endY = bounds.bottom,
            ),
        )
        scope.drawPath(
            topPath,
            Brush.linearGradient(
                0f to Color.White.copy(alpha = 0.5f),
                0.45f to Color.Transparent,
                1f to Color.Black.copy(alpha = 0.4f),
                start = Offset(bounds.left, bounds.top),
                end = Offset(bounds.right, bounds.bottom),
            ),
            style = Stroke(0.04f * unit, join = StrokeJoin.Round),
        )
        scope.drawPath(sidePath, Color(0xFF2A1A0C).copy(alpha = 0.45f), style = Stroke(0.012f * unit))
        if (robbed) scope.drawPath(topPath, Color(0xFF120C08).copy(alpha = 0.34f))
    }

    /** A small stamped motif per terrain (tree, sheep, wheat, bricks, pickaxe), so colour is never the only cue. */
    private fun glyph(terrain: Terrain, c: Offset) {
        if (terrain == Terrain.UNKNOWN || terrain == Terrain.DESERT) return
        val r = 0.15f
        scope.drawCircle(Color(0xFF1E140C).copy(alpha = 0.42f), r * unit, at(c))
        scope.drawCircle(Color(0xFFFFF1D6).copy(alpha = 0.35f), r * unit, at(c), style = Stroke(0.012f * unit))
        val ink = Color(0xFFFFF1D6).copy(alpha = 0.92f)
        val w = 0.018f * unit
        when (terrain) {
            Terrain.FOREST -> {
                poly(ink, listOf(c + Offset(0f, -0.1f), c + Offset(0.07f, 0.0f), c + Offset(-0.07f, 0.0f)))
                poly(ink, listOf(c + Offset(0f, -0.04f), c + Offset(0.09f, 0.07f), c + Offset(-0.09f, 0.07f)))
                line(ink, c + Offset(0f, 0.07f), c + Offset(0f, 0.11f), w)
            }
            Terrain.PASTURE -> {
                listOf(-0.045f, 0f, 0.045f).forEach { dx ->
                    scope.drawCircle(ink, 0.04f * unit, at(c + Offset(dx, 0.0f)))
                }
                scope.drawCircle(ink, 0.03f * unit, at(c + Offset(0.085f, -0.03f)))
                line(ink, c + Offset(-0.04f, 0.03f), c + Offset(-0.04f, 0.08f), w)
                line(ink, c + Offset(0.04f, 0.03f), c + Offset(0.04f, 0.08f), w)
            }
            Terrain.FIELDS -> {
                line(ink, c + Offset(0f, -0.1f), c + Offset(0f, 0.1f), w)
                listOf(-0.07f, -0.02f, 0.03f).forEach { dy ->
                    scope.drawOval(ink, at(c + Offset(-0.055f, dy - 0.015f)), Size(0.05f * unit, 0.03f * unit))
                    scope.drawOval(ink, at(c + Offset(0.005f, dy - 0.015f)), Size(0.05f * unit, 0.03f * unit))
                }
            }
            Terrain.HILLS -> listOf(-0.05f, 0.03f).forEachIndexed { row, dy ->
                val shift = if (row == 0) 0f else 0.04f
                listOf(-0.08f, 0f).forEach { dx ->
                    scope.drawRect(ink, at(c + Offset(dx + shift - 0.02f, dy)), Size(0.075f * unit, 0.05f * unit))
                }
            }
            Terrain.MOUNTAINS -> {
                line(ink, c + Offset(-0.07f, 0.09f), c + Offset(0.06f, -0.06f), w * 1.3f)
                scope.drawArc(
                    ink,
                    startAngle = 200f,
                    sweepAngle = 140f,
                    useCenter = false,
                    topLeft = at(c + Offset(-0.03f, -0.12f)),
                    size = Size(0.16f * unit, 0.12f * unit),
                    style = Stroke(w * 1.4f, cap = StrokeCap.Round),
                )
            }
            Terrain.DESERT, Terrain.UNKNOWN -> Unit
        }
    }

    private fun poly(color: Color, pts: List<Offset>) = scope.drawPath(screenPath(pts), color)

    private fun line(color: Color, a: Offset, b: Offset, width: Float) =
        scope.drawLine(color, at(a), at(b), width, StrokeCap.Round)

    /** A sawn wooden disc: the number carved in dark serif, red and larger for 6 and 8; pips give the odds. */
    private fun token(c: Offset, n: Int) {
        val hot = n == HOT_LOW || n == HOT_HIGH
        val radius = TOKEN_RADIUS * unit
        val disc = Path().apply { addOval(Rect(at(c), radius)) }
        scope.castShadow(disc, Offset(0.05f, 0.07f) * unit, 0.06f * unit, 0.55f)
        val wood = art[ArtAsset.TOKEN_WOOD]
        if (wood != null) {
            val tl = at(c) - Offset(radius, radius)
            scope.drawImage(
                wood,
                srcOffset = IntOffset.Zero,
                srcSize = IntSize(wood.width, wood.height),
                dstOffset = IntOffset(tl.x.roundToInt(), tl.y.roundToInt()),
                dstSize = IntSize((radius * 2).roundToInt(), (radius * 2).roundToInt()),
            )
        } else {
            scope.drawCircle(Color(0xFFE2C595), radius, at(c))
        }
        scope.drawCircle(
            Brush.radialGradient(
                listOf(Color.White.copy(alpha = 0.18f), Color.Transparent, Color.Black.copy(alpha = 0.25f)),
                center = at(c) - Offset(radius * 0.4f, radius * 0.4f),
                radius = radius * 1.8f,
            ),
            radius,
            at(c),
        )
        val ink = if (hot) HotInk else WoodInk
        val size = (if (hot) TOKEN_TEXT * HOT_SCALE else TOKEN_TEXT) * unit
        engrave(n.toString(), c + Offset(0f, -0.05f), size, ink)
        val pips = PIPS - abs(SEVEN - n)
        val gap = 0.062f
        repeat(pips) { i ->
            val p = c + Offset((i - (pips - 1) / 2f) * gap, 0.2f)
            scope.drawCircle(Color.White.copy(alpha = 0.4f), 0.022f * unit, at(p + Offset(0f, 0.008f)))
            scope.drawCircle(ink, 0.02f * unit, at(p))
        }
    }

    /** Text cut into wood: a light lip below each stroke, the stroke itself dark. */
    private fun engrave(value: String, center: Offset, sizePx: Float, ink: Color) {
        text(value, at(center) + Offset(0f, 0.016f * unit), sizePx, Color(0xFFFFF0D2).copy(alpha = 0.75f))
        text(value, at(center), sizePx, ink)
    }

    /** The robber: a turned charcoal pawn with a soft highlight, beside the token so the number stays readable. */
    private fun robber(hex: Int) {
        val c = geometry.hexCenters.getOrNull(hex) ?: return
        val base = c + Offset(-0.52f, 0.14f)
        val foot = Path().apply { addOval(Rect(at(base + Offset(0f, 0.2f)), 0.13f * unit)) }
        scope.castShadow(foot, Offset(0.06f, 0.07f) * unit, 0.06f * unit, 0.6f)
        val body = Path().apply {
            at(base + Offset(-0.15f, 0.22f)).let { moveTo(it.x, it.y) }
            at(base + Offset(0.15f, 0.22f)).let { lineTo(it.x, it.y) }
            at(base + Offset(0.07f, -0.08f)).let { lineTo(it.x, it.y) }
            at(base + Offset(-0.07f, -0.08f)).let { lineTo(it.x, it.y) }
            close()
        }
        val lit = Brush.radialGradient(
            listOf(Color(0xFF6B6570), Color(0xFF2C2830), Color(0xFF121014)),
            center = at(base + Offset(-0.08f, -0.12f)),
            radius = 0.4f * unit,
        )
        scope.drawPath(body, lit)
        scope.drawOval(lit, at(base + Offset(-0.15f, 0.17f)), Size(0.3f * unit, 0.1f * unit))
        scope.drawCircle(lit, 0.11f * unit, at(base + Offset(0f, -0.16f)))
        scope.drawCircle(Color.White.copy(alpha = 0.35f), 0.03f * unit, at(base + Offset(-0.04f, -0.2f)))
    }

    /** A port: two plank walkways from its corners out to a small pier, a rope-bound post and a parchment flag. */
    private fun port(anchor: PortAnchor, type: PortType) {
        val (a, b) = geometry.edgeEnds[anchor.edge]
        val planks = art[ArtAsset.PORT_PLANKS]
        listOf(a, b).forEach { v -> walkway(geometry.vertices[v], anchor.at, planks) }
        val deck = listOf(
            anchor.at + Offset(-0.26f, -0.12f),
            anchor.at + Offset(0.26f, -0.12f),
            anchor.at + Offset(0.26f, 0.2f),
            anchor.at + Offset(-0.26f, 0.2f),
        )
        val deckPath = screenPath(deck)
        scope.castShadow(deckPath, Offset(0.05f, 0.07f) * unit, 0.05f * unit, 0.5f)
        if (planks != null) textured(planks, deck, anchor.at, 0.7f) else scope.drawPath(deckPath, IslandPalette.Pier)
        scope.drawPath(deckPath, Color(0xFF3A2414).copy(alpha = 0.7f), style = Stroke(0.015f * unit))
        post(anchor.at + Offset(0.22f, 0.16f))
        post(anchor.at + Offset(-0.22f, 0.16f))
        flag(anchor.at + Offset(0f, -0.04f), type)
    }

    private fun walkway(from: Offset, to: Offset, planks: ImageBitmap?) {
        val dir = (to - from).let { it / it.getDistance() }
        val side = Offset(-dir.y, dir.x) * 0.05f
        val start = from + dir * 0.06f
        val pts = listOf(start + side, to + side, to - side, start - side)
        if (planks != null) {
            textured(planks, pts, from, 0.6f, filter = SideShade)
        } else {
            scope.drawPath(screenPath(pts), IslandPalette.Pier)
        }
    }

    private fun post(at: Offset) {
        val rope = art[ArtAsset.PORT_ROPE]
        val r = 0.045f
        scope.drawCircle(Color.Black.copy(alpha = 0.35f), r * unit, at(at + Offset(0.02f, 0.03f)))
        val ring = listOf(-1f to -1f, 1f to -1f, 1f to 1f, -1f to 1f).map { (x, y) -> at + Offset(x * r, y * r) }
        if (rope != null) {
            textured(rope, ring, at, 0.25f)
        } else {
            scope.drawPath(screenPath(ring), Color(0xFFB89A6A))
        }
        scope.drawCircle(Color(0xFF4A3018), r * 0.55f * unit, at(at))
    }

    /** The rate on a small parchment flag; a resource port also shows its card photo. */
    private fun flag(c: Offset, type: PortType) {
        val photo = art.port(type)
        val w = if (photo != null) 0.66f else 0.46f
        val rect = Rect(at(c + Offset(-w / 2, -0.15f)), at(c + Offset(w / 2, 0.13f)))
        val path = Path().apply {
            addRoundRect(RoundRect(rect, CornerRadius(0.04f * unit)))
        }
        scope.castShadow(path, Offset(0.03f, 0.04f) * unit, 0.04f * unit, 0.45f)
        scope.drawPath(
            path,
            Brush.verticalGradient(listOf(Color(0xFFF8EACB), Color(0xFFE2C994)), rect.top, rect.bottom),
        )
        scope.drawPath(path, Color(0xFF6E4A16), style = Stroke(0.018f * unit))
        val label = if (type == PortType.GENERIC) "3:1" else "2:1"
        val textCenter = if (photo != null) c + Offset(0.11f, -0.01f) else c + Offset(0f, -0.01f)
        text(label, at(textCenter), 0.22f * unit, WoodInk)
        if (photo != null) {
            val pc = at(c + Offset(-0.18f, -0.01f))
            val r = 0.105f * unit
            val disc = Path().apply { addOval(Rect(pc, r)) }
            scope.withTransform({ clipPath(disc) }) {
                val side = minOf(photo.width, photo.height)
                drawImage(
                    photo,
                    srcOffset = IntOffset((photo.width - side) / 2, (photo.height - side) / 2),
                    srcSize = IntSize(side, side),
                    dstOffset = IntOffset((pc.x - r).roundToInt(), (pc.y - r).roundToInt()),
                    dstSize = IntSize((2 * r).roundToInt(), (2 * r).roundToInt()),
                )
            }
            scope.drawCircle(Color(0xFF6E4A16), r, pc, style = Stroke(0.014f * unit))
        }
    }

    // ---- pieces ----

    private fun road(edge: Int, color: Color) {
        val (a, b) = shortened(edge)
        val lift = Offset(0f, 0.05f) * unit
        scope.drawLine(
            Color.Black.copy(alpha = 0.32f),
            a + Offset(0.07f, 0.1f) * unit,
            b + Offset(0.07f, 0.1f) * unit,
            0.17f * unit,
            StrokeCap.Round,
        )
        scope.drawLine(PieceEdge, a + lift, b + lift, 0.17f * unit, StrokeCap.Round)
        scope.drawLine(lerp(color, Color.Black, 0.45f), a + lift, b + lift, 0.13f * unit, StrokeCap.Round)
        scope.drawLine(PieceEdge, a, b, 0.17f * unit, StrokeCap.Round)
        scope.drawLine(color, a, b, 0.13f * unit, StrokeCap.Round)
        val shine = Offset(-0.012f, -0.025f) * unit
        scope.drawLine(
            lerp(color, Color.White, 0.5f).copy(alpha = 0.8f),
            a + shine,
            b + shine,
            0.035f * unit,
            StrokeCap.Round,
        )
    }

    private fun shortened(edge: Int): Pair<Offset, Offset> {
        val (va, vb) = geometry.edgeEnds[edge]
        val a = geometry.vertices[va]
        val b = geometry.vertices[vb]
        val d = (b - a) * 0.16f
        return at(a + d) to at(b - d)
    }

    /**
     * A painted wooden house (or city) as a solid block: every wall and roof edge facing away from the viewer is
     * extruded back toward the top right, shaded by which way it faces (roofs lit, right walls in shade), then the
     * front face goes on top with a light-to-dark gradient and a dark edge.
     */
    private fun building(vertex: Int, color: Color, kind: BuildingKind) {
        val c = geometry.vertices.getOrNull(vertex) ?: return
        val s = if (kind == BuildingKind.CITY) 0.3f else 0.23f
        val pts = (if (kind == BuildingKind.CITY) CITY else HOUSE).map { (x, y) -> c + Offset(x * s, y * s) }
        val front = screenPath(pts)
        scope.castShadow(front, Offset(0.1f, 0.13f) * unit, 0.06f * unit, 0.55f)
        val depth = Offset(0.55f, -0.32f) * s
        val centroid = pts.reduce { acc, p -> acc + p } / pts.size.toFloat()
        pts.indices.forEach { i ->
            val a = pts[i]
            val b = pts[(i + 1) % pts.size]
            val edge = b - a
            var n = Offset(edge.y, -edge.x).let { it / it.getDistance() }
            if ((((a + b) / 2f) - centroid).let { it.x * n.x + it.y * n.y } < 0) n = -n
            if (n.x * depth.x + n.y * depth.y <= 0f) return@forEach
            val face = screenPath(listOf(a, b, b + depth, a + depth))
            // Up-facing (roof) faces catch the light; right-facing walls fall into shade.
            val shade = if (n.y < -0.3f) lerp(color, Color.White, 0.12f) else lerp(color, Color.Black, 0.42f)
            scope.drawPath(face, shade)
            scope.drawPath(face, PieceEdge, style = Stroke(0.022f * unit, join = StrokeJoin.Round))
        }
        val b = front.getBounds()
        scope.drawPath(
            front,
            Brush.linearGradient(
                listOf(lerp(color, Color.White, 0.3f), color, lerp(color, Color.Black, 0.18f)),
                start = Offset(b.left, b.top),
                end = Offset(b.right, b.bottom),
            ),
        )
        scope.drawPath(front, PieceEdge, style = Stroke(0.026f * unit, join = StrokeJoin.Round))
    }

    // ---- legal targets ----

    private fun vertexTarget(vertex: Int, selected: Boolean) {
        val c = at(geometry.vertices[vertex])
        val glow = (if (selected) 0.34f else 0.26f) * unit
        scope.drawCircle(
            Brush.radialGradient(listOf(IslandPalette.Highlight.copy(alpha = 0.85f), Color.Transparent), c, glow),
            glow,
            c,
        )
        if (selected) {
            scope.drawCircle(IslandPalette.Highlight, 0.17f * unit, c)
            scope.drawCircle(PieceEdge, 0.17f * unit, c, style = Stroke(0.04f * unit))
        } else {
            scope.drawCircle(Color.White.copy(alpha = 0.9f), 0.11f * unit, c, style = Stroke(0.035f * unit))
        }
    }

    private fun edgeTarget(edge: Int, selected: Boolean) {
        val (a, b) = shortened(edge)
        scope.drawLine(IslandPalette.Highlight.copy(alpha = 0.45f), a, b, 0.3f * unit, StrokeCap.Round)
        if (selected) {
            scope.drawLine(PieceEdge, a, b, 0.2f * unit, StrokeCap.Round)
            scope.drawLine(IslandPalette.Highlight, a, b, 0.14f * unit, StrokeCap.Round)
        } else {
            scope.drawLine(Color.White.copy(alpha = 0.9f), a, b, 0.06f * unit, StrokeCap.Round)
        }
    }

    private fun hexTarget(hex: Int, selected: Boolean) {
        val path = screenPath(corners(hex, 0.9f))
        if (selected) scope.drawPath(path, IslandPalette.Highlight.copy(alpha = 0.3f))
        scope.drawPath(
            path,
            IslandPalette.Highlight.copy(alpha = 0.5f),
            style = Stroke(0.16f * unit, join = StrokeJoin.Round),
        )
        scope.drawPath(
            path,
            if (selected) IslandPalette.Highlight else Color.White.copy(alpha = 0.9f),
            style = Stroke((if (selected) 0.08f else 0.04f) * unit, join = StrokeJoin.Round),
        )
    }

    private fun text(value: String, center: Offset, sizePx: Float, color: Color) {
        val style = with(scope) {
            TextStyle(color = color, fontSize = sizePx.toSp(), fontFamily = CinzelFamily, fontWeight = FontWeight.Bold)
        }
        val layout = measurer.measure(value, style)
        scope.drawText(layout, topLeft = center - Offset(layout.size.width / 2f, layout.size.height / 2f))
    }

    private companion object {
        const val HOT_LOW = 6
        const val HOT_HIGH = 8
        const val SEVEN = 7
        const val PIPS = 6

        /** Tile side depth, world units (about 8 dp at the fitted zoom on a phone). */
        const val THICKNESS = 0.2f
        const val TILE = 0.972f
        const val BEACH = 1.07f
        const val LAGOON = 1.24f
        const val LAGOON_TILE = 3f
        const val LAGOON_GLOW = 0.5f
        const val TILE_SPAN = 2.2f
        const val SHADOW_ALPHA = 0.6f
        const val TOKEN_RADIUS = 0.33f
        const val TOKEN_TEXT = 0.3f
        const val HOT_SCALE = 1.15f

        val WoodInk = Color(0xFF3B2414)
        val HotInk = Color(0xFF9C1C12)
        val PieceEdge = Color(0xFF1E140C)
        val Lagoon = Color(0xFFAAECE2)

        /** Sides: the same texture 40 % darker (research/05 §3.2). */
        val SideShade = ColorFilter.lighting(Color(0xFF999999), Color.Black)

        /** Beach sand: the desert texture lifted toward a pale, warm sand. */
        val SandLift = ColorFilter.lighting(Color(0xFFE0D6C0), Color(0xFF3A3020))

        /** Outline points (unit box, y down) of a settlement: a house. */
        val HOUSE = listOf(-1f to 0.8f, 1f to 0.8f, 1f to -0.2f, 0f to -1f, -1f to -0.2f)

        /** A city: a house with a wider hall on its right. */
        val CITY = listOf(
            -1f to 0.8f,
            1f to 0.8f,
            1f to -0.1f,
            0.2f to -0.1f,
            0.2f to -0.5f,
            -0.4f to -1f,
            -1f to -0.5f,
        )
    }
}
