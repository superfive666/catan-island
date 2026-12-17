package io.github.superfive666.catanisland.ui.game.board

import android.graphics.BlurMaskFilter
import android.graphics.DashPathEffect
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.graphics.BlendMode
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.ImageShader
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.ShaderBrush
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.asAndroidPath
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import io.github.superfive666.catanisland.data.net.BoardState
import io.github.superfive666.catanisland.data.net.Terrain
import io.github.superfive666.catanisland.ui.art.ArtAsset
import io.github.superfive666.catanisland.ui.art.castShadow
import io.github.superfive666.catanisland.ui.art.drawResourceIcon
import io.github.superfive666.catanisland.ui.game.Pick
import io.github.superfive666.catanisland.ui.game.Target
import io.github.superfive666.catanisland.ui.theme.CinzelFamily
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.roundToInt
import kotlin.math.sin
import kotlin.math.sqrt

/**
 * Draws one frame of the island as a miniature on the table (research/05 §3.1-3.5): textured tiles with cut sides
 * and one soft shadow toward the bottom right (the key light is top-left), shallows with surf and a beach around the
 * coast, log-slice number discs with engraved serif numbers, plank jetties flying parchment pennants, and lacquered
 * wooden pieces.
 * Every size is in world units (one hex radius) times the projection scale, so the art zooms as a whole. Any
 * texture still decoding falls back to flat colour.
 */
internal class BoardPainter(
    internal val scope: DrawScope,
    internal val geometry: BoardGeometry,
    private val projection: BoardProjection,
    private val measurer: TextMeasurer,
    internal val art: BoardArt,
) {
    internal val unit = projection.scale
    private val shaders = HashMap<ImageBitmap, ShaderBrush>()

    internal fun at(world: Offset) = projection.toScreen(world)

    fun paint(board: BoardState, pick: Pick, selected: Target?) {
        val order = geometry.hexCenters.indices.sortedWith(
            compareBy({
                geometry.hexCenters[it].y
            }, { geometry.hexCenters[it].x }),
        )
        islandShadow()
        lagoon()
        shore()
        board.ports.indices.forEach { slot -> geometry.ports.getOrNull(slot)?.let { jetty(it) } }
        beach()
        order.forEach { tile(it, board.terrain.getOrElse(it) { Terrain.UNKNOWN }, it == board.robberHex) }
        order.forEach { hex ->
            val c = geometry.hexCenters[hex]
            glyph(board.terrain.getOrElse(hex) { Terrain.UNKNOWN }, c + Offset(0f, -0.55f))
            val token = board.tokens.getOrElse(hex) { 0 }
            if (token != 0) token(c + Offset(0f, 0.06f), token)
        }
        // Pennants after the land: a pole planted on a jetty off the south coast flies in front of the tiles.
        board.ports.forEachIndexed { slot, type -> geometry.ports.getOrNull(slot)?.let { pennant(it, type) } }
        if (pick is Pick.RobberHexes) pick.victims.keys.forEach { hexTarget(it, selected == Target.Hex(it)) }
        if (pick is Pick.Edges) pick.ids.forEach { edgeTarget(it, selected == Target.Edge(it)) }
        board.roads.forEach { road(it.edge, IslandPalette.seat(it.seat)) }
        board.buildings.forEach { building(it.vertex, IslandPalette.seat(it.seat), it.kind) }
        // The robber stands inside its tile, in front of the pieces on the tile's corners: never hidden by them.
        robber(board.robberHex)
        if (pick is Pick.Vertices) pick.ids.forEach { vertexTarget(it, selected == Target.Vertex(it)) }
    }

    // ---- geometry helpers ----

    private fun corners(hex: Int, inflate: Float): List<Offset> {
        val c = geometry.hexCenters[hex]
        return geometry.hexCorners[hex].map { c + (geometry.vertices[it] - c) * inflate }
    }

    /** The tile's top face and its cut sides under the island's camera: the top face and its copy at the table. */
    private fun prism(hex: Int, inflate: Float): List<Offset> {
        val top = corners(hex, inflate)
        val drop = BoardCamera.Rise * (-THICKNESS / -BoardCamera.Rise.y)
        return convexHull(top + top.map { it + drop })
    }

    internal fun screenPath(points: List<Offset>, into: Path = Path()): Path = into.apply {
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
    internal fun textured(
        image: ImageBitmap,
        points: List<Offset>,
        anchor: Offset,
        worldPerImage: Float,
        filter: ColorFilter? = null,
        alpha: Float = 1f,
        blendMode: BlendMode = DrawScope.DefaultBlendMode,
    ) = texturedUnion(image, listOf(points), anchor, worldPerImage, filter, alpha, blendMode)

    /** [textured] for several polygons filled as one shape (their union, so translucent fills never double). */
    private fun texturedUnion(
        image: ImageBitmap,
        polygons: List<List<Offset>>,
        anchor: Offset,
        worldPerImage: Float,
        filter: ColorFilter? = null,
        alpha: Float = 1f,
        blendMode: BlendMode = DrawScope.DefaultBlendMode,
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
        }) { drawPath(local, brush(image), alpha = alpha, colorFilter = filter, blendMode = blendMode) }
    }

    // ---- island ----

    private fun islandShadow() {
        val path = Path()
        geometry.hexCenters.indices.forEach { screenPath(prism(it, 1.02f), path) }
        scope.castShadow(path, Offset(0.13f, 0.18f) * unit, 0.2f * unit, SHADOW_ALPHA)
    }

    /**
     * The water around the coast, deep to shallow: a pale green glow over sand far out, then pebbles seen through
     * clear water, thinning step by step into the deep teal along shorelines that wander like a real coast
     * ([Coast]), never along the tiles' hexagons.
     */
    private fun lagoon() {
        val coast = Coast.of(geometry)
        scope.castShadow(screenPath(coast.line(1.5f, 0.12f, 1)), Offset.Zero, 0.42f * unit, LAGOON_GLOW, Lagoon)
        art[ArtAsset.SEA_SHALLOW]?.let { shallow ->
            SHALLOW_STEPS.forEachIndexed { i, (inflate, alpha) ->
                texturedUnion(
                    shallow,
                    listOf(coast.line(inflate, 0.1f, i + 2)),
                    Offset.Zero,
                    LAGOON_TILE,
                    filter = UnderWater,
                    alpha = alpha,
                )
            }
        }
        // Light through shallow water over sand: turquoise near the beach, fading out to sea.
        scope.castShadow(screenPath(coast.line(1.3f, 0.07f, 9)), Offset.Zero, 0.16f * unit, 0.35f, Shallows)
    }

    /**
     * The shore: an irregular sand beach around the tiles, darker where the sea has wet it, and surf along it as broken
     * lines of foam of uneven width, a brighter one where the waves break and fainter ones farther out.
     */
    private fun shore() {
        val coast = Coast.of(geometry)
        val beach = coast.line(1.16f, 0.045f, 7)
        val beachPath = screenPath(beach)
        val sand = art.terrain(Terrain.DESERT)
        if (sand != null) {
            texturedUnion(sand, listOf(beach), Offset.Zero, 2.4f, filter = SandLift)
        } else {
            scope.drawPath(beachPath, Color(0xFFE9D7A8))
        }
        scope.withTransform({ clipPath(beachPath) }) {
            foam(beachPath, 0.09f, 0.5f, 0.04f, WetSand)
        }
        foam(beachPath, 0.045f, 0.95f, 0.008f, Foam, dashes = SURF)
        foam(screenPath(coast.line(1.23f, 0.07f, 11)), 0.05f, 0.4f, 0.03f, Foam, dashes = SWELL)
        foam(screenPath(coast.line(1.32f, 0.08f, 13)), 0.035f, 0.2f, 0.03f, Foam, dashes = SWELL)
    }

    /**
     * A line of [color] along [outline], [width] wide and blurred by [blur] (world units), broken into [dashes]
     * (world units, on and off) when given.
     */
    private fun foam(
        outline: Path,
        width: Float,
        alpha: Float,
        blur: Float,
        color: Color,
        dashes: FloatArray? = null,
    ) {
        val paint = android.graphics.Paint(android.graphics.Paint.ANTI_ALIAS_FLAG).apply {
            style = android.graphics.Paint.Style.STROKE
            strokeWidth = width * unit
            strokeJoin = android.graphics.Paint.Join.ROUND
            strokeCap = android.graphics.Paint.Cap.ROUND
            this.color = color.copy(alpha = alpha).toArgb()
            if (blur > 0f) maskFilter = BlurMaskFilter(blur * unit, BlurMaskFilter.Blur.NORMAL)
            if (dashes != null) pathEffect = DashPathEffect(FloatArray(dashes.size) { dashes[it] * unit }, 0f)
        }
        scope.drawIntoCanvas { it.nativeCanvas.drawPath(outline.asAndroidPath(), paint) }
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
        val span = TerrainLook.span(terrain)
        val anchor = c - Offset(1f, 1f) + Offset((hex * 0.37f) % 1f, (hex * 0.61f) % 1f) * span * 0.4f
        val side = prism(hex, TILE)
        val top = corners(hex, TILE)
        if (texture != null) {
            textured(texture, side, anchor, span, filter = SideShade)
            textured(texture, top, anchor, span, filter = TerrainLook.filter(terrain))
        } else {
            scope.drawPath(screenPath(side), lerp(IslandPalette.terrain(terrain), Color.Black, 0.4f))
            scope.drawPath(screenPath(top), IslandPalette.terrain(terrain))
        }
        val topPath = screenPath(top)
        val sidePath = screenPath(side)
        val bounds = sidePath.getBounds()
        if (terrain == Terrain.FOREST) canopyDepth(hex, c, topPath)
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
        if (robbed) scope.drawPath(topPath, Color(0xFF120C08).copy(alpha = 0.24f))
    }

    /**
     * A wood seen from above is a canopy with depth: crowns lit on their top-left, the floor dark between them. The
     * texture's moss clumps are scaled up to crown size by [TerrainLook]; on top of that each forest tile gets a
     * stand of soft crown volumes (a shade below and right, a sunlit cap above and left) at fixed spots per tile,
     * nearer crowns overlapping farther ones, plus the shade the canopy casts on itself toward the lower edge.
     */
    private fun canopyDepth(hex: Int, c: Offset, top: Path) {
        scope.withTransform({ clipPath(top) }) {
            crownsOf(hex).forEach { (p, r) ->
                val centre = at(c + p)
                val radius = r * unit
                drawCircle(
                    Brush.radialGradient(
                        listOf(Color(0xFF020A02).copy(alpha = 0.55f), Color.Transparent),
                        center = centre + Offset(0.3f, 0.4f) * radius,
                        radius = radius * 1.25f,
                    ),
                    radius * 1.25f,
                    centre + Offset(0.3f, 0.4f) * radius,
                )
                drawCircle(
                    Brush.radialGradient(
                        0f to CrownLight.copy(alpha = 0.6f),
                        0.45f to CrownMid.copy(alpha = 0.35f),
                        1f to Color.Transparent,
                        center = centre - Offset(0.35f, 0.35f) * radius,
                        radius = radius * 1.1f,
                    ),
                    radius,
                    centre,
                )
            }
        }
        scope.drawPath(
            top,
            Brush.radialGradient(
                0f to Color(0xFFFFF3C0).copy(alpha = 0.12f),
                0.55f to Color.Transparent,
                1f to Color(0xFF041004).copy(alpha = 0.4f),
                center = at(c) - Offset(0.3f, 0.35f) * unit,
                radius = 1.25f * unit,
            ),
        )
    }

    /** Fixed crown spots for a forest tile (offset from its centre, radius), back to front; the same every frame. */
    private fun crownsOf(hex: Int): List<Pair<Offset, Float>> {
        var seed = hex * 7919 + 17
        fun next(): Float {
            seed = (seed * 1103515245 + 12345) and 0x7fffffff
            return (seed % 10_000) / 10_000f
        }
        return List(CROWNS) {
            val a = next() * 2 * Math.PI.toFloat()
            val d = 0.85f * sqrt(next())
            Offset(cos(a) * d, sin(a) * d) to (0.13f + next() * 0.09f)
        }.sortedBy { it.first.y }
    }

    /** The terrain's stamp (tree, sheep, wheat, bricks, pickaxe), so colour is never the only cue. */
    private fun glyph(terrain: Terrain, c: Offset) {
        val resource = TerrainLook.resource(terrain) ?: return
        val r = 0.15f
        scope.drawCircle(Color(0xFF1E140C).copy(alpha = 0.42f), r * unit, at(c))
        scope.drawCircle(Color(0xFFFFF1D6).copy(alpha = 0.35f), r * unit, at(c), style = Stroke(0.012f * unit))
        scope.drawResourceIcon(resource, at(c), 0.3f * unit * 0.85f, Color(0xFFFFF1D6).copy(alpha = 0.92f))
    }

    /**
     * A sawn slice of log: its cut edge below (the disc's thickness), the end grain with its growth rings and a dark
     * bark rim, and the number carved in dark serif (red and larger for 6 and 8); pips give the odds.
     */
    private fun token(c: Offset, n: Int) {
        val hot = n == HOT_LOW || n == HOT_HIGH
        val radius = TOKEN_RADIUS * unit
        val centre = at(c)
        val disc = Path().apply { addOval(Rect(centre, radius)) }
        scope.castShadow(disc, Offset(0.05f, 0.09f) * unit, 0.06f * unit, 0.55f)
        scope.drawCircle(Color(0xFF6A4320), radius, centre + Offset(0f, TOKEN_EDGE * unit))
        scope.drawCircle(
            Color(0xFF3A2410).copy(alpha = 0.5f),
            radius,
            centre + Offset(0f, TOKEN_EDGE * unit),
            style = Stroke(0.012f * unit),
        )
        val wood = art[ArtAsset.TOKEN_WOOD]
        if (wood != null) {
            val tl = centre - Offset(radius, radius)
            scope.drawImage(
                wood,
                srcOffset = IntOffset.Zero,
                srcSize = IntSize(wood.width, wood.height),
                dstOffset = IntOffset(tl.x.roundToInt(), tl.y.roundToInt()),
                dstSize = IntSize((radius * 2).roundToInt(), (radius * 2).roundToInt()),
                colorFilter = EndGrain,
            )
        } else {
            scope.drawCircle(Color(0xFFE2C595), radius, centre)
        }
        // Growth rings around a pith a little off centre, as in a real log: drawn over the photo so they still read
        // at the size of a token.
        val pith = centre + Offset(0.035f, -0.03f) * unit
        RINGS.forEachIndexed { i, k ->
            scope.drawCircle(
                RingInk.copy(alpha = 0.34f + 0.06f * i),
                radius * k,
                pith,
                style = Stroke(0.017f * unit),
            )
        }
        scope.drawCircle(Bark, radius * 0.965f, centre, style = Stroke(radius * 0.08f))
        scope.drawCircle(
            Brush.radialGradient(
                listOf(Color.White.copy(alpha = 0.2f), Color.Transparent, Color.Black.copy(alpha = 0.22f)),
                center = centre - Offset(radius * 0.4f, radius * 0.4f),
                radius = radius * 1.8f,
            ),
            radius,
            centre,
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
    internal fun engrave(value: String, center: Offset, sizePx: Float, ink: Color) {
        text(value, at(center) + Offset(0f, 0.016f * unit), sizePx, Color(0xFFFFF0D2).copy(alpha = 0.75f))
        text(value, at(center), sizePx, ink)
    }

    private fun shortened(edge: Int): Pair<Offset, Offset> {
        val (va, vb) = geometry.edgeEnds[edge]
        val a = geometry.vertices[va]
        val b = geometry.vertices[vb]
        val d = (b - a) * 0.16f
        return at(a + d) to at(b - d)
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
        const val LAGOON_TILE = 3f
        const val LAGOON_GLOW = 0.55f
        const val SHADOW_ALPHA = 0.6f

        /** The shallows, outermost first: (how far the coast is grown, opacity of the pebbles at that step). */
        val SHALLOW_STEPS = listOf(1.6f to 0.14f, 1.48f to 0.22f, 1.37f to 0.32f, 1.26f to 0.48f)

        /** Breaking surf along the beach, and the swell's broken lines farther out (on, off, ... in world units). */
        val SURF = floatArrayOf(0.5f, 0.06f, 0.22f, 0.1f, 0.8f, 0.05f, 0.14f, 0.12f)
        val SWELL = floatArrayOf(0.3f, 0.16f, 0.12f, 0.22f, 0.45f, 0.2f)

        const val TOKEN_RADIUS = 0.33f
        const val TOKEN_EDGE = 0.045f
        const val TOKEN_TEXT = 0.3f
        const val HOT_SCALE = 1.15f

        /** Growth rings, as shares of the token's radius. */
        val RINGS = listOf(0.18f, 0.33f, 0.48f, 0.63f, 0.78f)

        val HotInk = Color(0xFF9C1C12)
        val PieceEdge = Color(0xFF1E140C)
        val Lagoon = Color(0xFFA6DCCB)
        val Shallows = Color(0xFF7FD6C4)
        val WetSand = Color(0xFF8A7552)
        val RingInk = Color(0xFF5A3418)
        val Bark = Color(0xFF4A2C14).copy(alpha = 0.8f)

        /** Tree crowns: sunlit leaves on top, the body of the crown below. */
        val CrownLight = Color(0xFFB4D070)
        val CrownMid = Color(0xFF4E7A2A)
        const val CROWNS = 22

        /** Sides: the same texture 40 % darker (research/05 §3.2). */
        val SideShade = ColorFilter.lighting(Color(0xFF999999), Color.Black)

        /** Beach sand: the desert texture lifted toward a pale, warm sand. */
        val SandLift = ColorFilter.lighting(Color(0xFFE0D6C0), Color(0xFF3A3020))

        /** Pebbles seen through a hand's depth of clear water: tinted toward the sea's green. */
        val UnderWater = ColorFilter.lighting(Color(0xFFB0DCCF), Color(0xFF08201C))

        /** The log slice's end grain with more contrast, so its rings survive at token size. */
        val EndGrain = matrix(1.3f, 1.3f, 1.3f, -40f)

        fun matrix(r: Float, g: Float, b: Float, offset: Float): ColorFilter = ColorFilter.colorMatrix(
            ColorMatrix(
                floatArrayOf(
                    r, 0f, 0f, 0f, offset,
                    0f, g, 0f, 0f, offset,
                    0f, 0f, b, 0f, offset,
                    0f, 0f, 0f, 1f, 0f,
                ),
            ),
        )
    }
}

internal val WoodInk = Color(0xFF3B2414)
internal val Foam = Color(0xFFF4FBF6)
