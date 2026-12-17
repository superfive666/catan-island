package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextMeasurer
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.toSize
import io.github.superfive666.catanisland.data.net.BoardState
import io.github.superfive666.catanisland.data.net.BuildingKind
import io.github.superfive666.catanisland.data.net.PortType
import io.github.superfive666.catanisland.data.net.Terrain
import io.github.superfive666.catanisland.ui.game.Pick
import io.github.superfive666.catanisland.ui.game.Target
import kotlin.math.abs

/** Margin between the island's bounds and the canvas edge. */
val BoardPadding = 6.dp

/**
 * Finger radius for picking: a tap selects the nearest *legal* target within it. 28 dp makes a 56 dp disc, above
 * the 48 dp touch target guideline, while legal targets are sparse enough (distance rule, roads next to one
 * settlement) that nearest-wins is never a coin toss; pinch-zoom shrinks it in world units for crowded spots.
 */
val TouchRadius = 28.dp

/**
 * The island table: terrain, number tokens, ports, pieces in seat colours, the robber, and the legal targets of
 * [pick] highlighted ([selected] strongest). Pinch to zoom (1-3x) and drag to pan; a tap picks the nearest legal
 * target ([onSelect]), never submits: the dock confirms. Purely a function of [board] plus the local viewport.
 */
@Composable
fun IslandBoard(
    geometry: BoardGeometry,
    board: BoardState,
    pick: Pick,
    selected: Target?,
    onSelect: (Target) -> Unit,
    description: String,
    fitLabel: String,
    modifier: Modifier = Modifier,
) {
    var size by remember { mutableStateOf(Size.Zero) }
    var viewport by remember { mutableStateOf(Viewport()) }
    val density = LocalDensity.current
    val paddingPx = with(density) { BoardPadding.toPx() }
    val touchPx = with(density) { TouchRadius.toPx() }
    val currentPick by rememberUpdatedState(pick)
    val currentOnSelect by rememberUpdatedState(onSelect)
    val measurer = rememberTextMeasurer()

    Box(modifier) {
        Canvas(
            Modifier
                .fillMaxSize()
                .onSizeChanged {
                    size = it.toSize()
                    viewport = Viewport()
                }
                .pointerInput(geometry) {
                    detectTransformGestures { centroid, pan, zoom, _ ->
                        viewport = viewport.transformed(centroid, pan, zoom, size)
                    }
                }
                .pointerInput(geometry) {
                    detectTapGestures { tap ->
                        val projection = BoardProjection(geometry.bounds, size, viewport, paddingPx)
                        pickAt(geometry, currentPick, projection, tap, touchPx)?.let(currentOnSelect)
                    }
                }
                .testTag("board")
                .semantics { contentDescription = description },
        ) {
            val projection = BoardProjection(geometry.bounds, this.size, viewport, paddingPx)
            BoardPainter(this, geometry, projection, measurer).paint(board, pick, selected)
        }
        if (viewport.zoom > 1f) {
            Surface(
                color = MaterialTheme.colorScheme.surface.copy(alpha = 0.85f),
                shape = MaterialTheme.shapes.small,
                modifier = Modifier.align(Alignment.BottomStart).padding(6.dp),
            ) {
                TextButton(onClick = { viewport = Viewport() }, modifier = Modifier.testTag("board_fit")) {
                    Text(fitLabel)
                }
            }
        }
    }
}

/** The legal target of [pick] under a tap at [screen], if any. */
fun pickAt(geometry: BoardGeometry, pick: Pick, projection: BoardProjection, screen: Offset, touchPx: Float): Target? {
    val world = projection.toWorld(screen)
    val radius = touchPx / projection.scale
    return when (pick) {
        Pick.None -> null
        is Pick.Vertices -> BoardHit.vertex(geometry, pick.ids, world, radius)?.let(Target::Vertex)
        is Pick.Edges -> BoardHit.edge(geometry, pick.ids, world, radius)?.let(Target::Edge)
        is Pick.RobberHexes -> BoardHit.hex(geometry, pick.victims.keys, world, radius)?.let(Target::Hex)
    }
}

/** Draws one frame; every size is in world units times the projection scale, so the art zooms as a whole. */
private class BoardPainter(
    private val scope: DrawScope,
    private val geometry: BoardGeometry,
    private val projection: BoardProjection,
    private val measurer: TextMeasurer,
) {
    private val unit = projection.scale

    private fun at(world: Offset) = projection.toScreen(world)

    fun paint(board: BoardState, pick: Pick, selected: Target?) {
        geometry.hexCenters.indices.forEach { hexShape(it, 1.1f, IslandPalette.Shallows) }
        board.ports.forEachIndexed { slot, type -> geometry.ports.getOrNull(slot)?.let { port(it, type) } }
        geometry.hexCenters.indices.forEach { hex(it, board) }
        if (pick is Pick.RobberHexes) pick.victims.keys.forEach { hexTarget(it, selected == Target.Hex(it)) }
        robber(board.robberHex)
        if (pick is Pick.Edges) pick.ids.forEach { edgeTarget(it, selected == Target.Edge(it)) }
        board.roads.forEach { road(it.edge, IslandPalette.seat(it.seat)) }
        board.buildings.forEach { building(it.vertex, IslandPalette.seat(it.seat), it.kind) }
        if (pick is Pick.Vertices) pick.ids.forEach { vertexTarget(it, selected == Target.Vertex(it)) }
    }

    private fun hexPath(hex: Int, inflate: Float): Path {
        val c = geometry.hexCenters[hex]
        return Path().apply {
            geometry.hexCorners[hex].forEachIndexed { i, v ->
                val p = at(c + (geometry.vertices[v] - c) * inflate)
                if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y)
            }
            close()
        }
    }

    private fun hexShape(hex: Int, inflate: Float, color: Color) = scope.drawPath(hexPath(hex, inflate), color)

    private fun hex(hex: Int, board: BoardState) {
        val terrain = board.terrain.getOrElse(hex) { Terrain.UNKNOWN }
        val path = hexPath(hex, 0.97f)
        scope.drawPath(path, IslandPalette.terrain(terrain))
        scope.drawPath(path, IslandPalette.Ink.copy(alpha = 0.35f), style = Stroke(width = 0.03f * unit))
        val c = geometry.hexCenters[hex]
        glyph(terrain, c + Offset(0f, -0.52f))
        val token = board.tokens.getOrElse(hex) { 0 }
        if (token != 0) token(c + Offset(0f, 0.08f), token)
        if (hex == board.robberHex) scope.drawPath(path, Color.Black.copy(alpha = 0.32f))
    }

    /** A tiny terrain motif (our own): trees, bricks, a flock, furrows, peaks, dunes. */
    private fun glyph(terrain: Terrain, c: Offset) {
        val ink = IslandPalette.Ink.copy(alpha = 0.45f)
        val s = 0.13f
        when (terrain) {
            Terrain.FOREST -> listOf(-1.2f, 0f, 1.2f).forEach { dx ->
                triangle(c + Offset(dx * s, 0f), s * 0.9f, Color(0xFF1C4A26))
            }
            Terrain.MOUNTAINS -> {
                triangle(c + Offset(-0.6f * s, 0f), s * 1.3f, Color(0xFF5E636B))
                triangle(c + Offset(0.7f * s, 0.15f * s), s, Color(0xFF6F757E))
            }
            Terrain.HILLS -> listOf(-1f, 0f, 1f).forEach { dx ->
                scope.drawRect(
                    Color(0xFF8E3B1E),
                    topLeft = at(c + Offset(dx * s - 0.4f * s, -0.25f * s)),
                    size = Size(0.8f * s * unit, 0.5f * s * unit),
                )
            }
            Terrain.PASTURE -> listOf(-1f, 0f, 1f).forEach { dx ->
                scope.drawCircle(Color.White.copy(alpha = 0.85f), 0.42f * s * unit, at(c + Offset(dx * s, 0f)))
            }
            Terrain.FIELDS -> listOf(-0.5f, 0.5f).forEach { dy ->
                scope.drawLine(
                    ink,
                    at(c + Offset(-1.4f * s, dy * s)),
                    at(c + Offset(1.4f * s, dy * s)),
                    0.05f * unit,
                    StrokeCap.Round,
                )
            }
            Terrain.DESERT -> scope.drawArc(
                ink,
                startAngle = 200f,
                sweepAngle = 140f,
                useCenter = false,
                topLeft = at(c + Offset(-1.5f * s, -0.4f * s)),
                size = Size(3f * s * unit, 1.6f * s * unit),
                style = Stroke(0.04f * unit),
            )
            Terrain.UNKNOWN -> Unit
        }
    }

    private fun triangle(c: Offset, r: Float, color: Color) {
        val path = Path().apply {
            at(c + Offset(0f, -r)).let { moveTo(it.x, it.y) }
            at(c + Offset(r * 0.8f, r * 0.6f)).let { lineTo(it.x, it.y) }
            at(c + Offset(-r * 0.8f, r * 0.6f)).let { lineTo(it.x, it.y) }
            close()
        }
        scope.drawPath(path, color)
    }

    /** Number token: red and larger for 6 and 8, pips for the odds (dice combinations). */
    private fun token(c: Offset, n: Int) {
        val hot = n == HOT_LOW || n == HOT_HIGH
        val radius = (if (hot) 0.36f else 0.32f) * unit
        scope.drawCircle(IslandPalette.Cream, radius, at(c))
        scope.drawCircle(IslandPalette.Ink.copy(alpha = 0.6f), radius, at(c), style = Stroke(0.025f * unit))
        val color = if (hot) IslandPalette.Hot else IslandPalette.Ink
        text(n.toString(), at(c + Offset(0f, -0.05f)), (if (hot) 0.34f else 0.28f) * unit, color, bold = hot)
        val pips = PIPS - abs(SEVEN - n)
        val gap = 0.07f
        repeat(pips) { i ->
            val x = (i - (pips - 1) / 2f) * gap
            scope.drawCircle(color, 0.022f * unit, at(c + Offset(x, 0.19f)))
        }
    }

    /** The robber: a hooded figure in charcoal with a light rim, beside the token so the number stays readable. */
    private fun robber(hex: Int) {
        val c = geometry.hexCenters.getOrNull(hex) ?: return
        val base = c + Offset(-0.5f, 0.12f)
        val body = Path().apply {
            at(base + Offset(-0.15f, 0.22f)).let { moveTo(it.x, it.y) }
            at(base + Offset(0.15f, 0.22f)).let { lineTo(it.x, it.y) }
            at(base + Offset(0.08f, -0.08f)).let { lineTo(it.x, it.y) }
            at(base + Offset(-0.08f, -0.08f)).let { lineTo(it.x, it.y) }
            close()
        }
        val head = at(base + Offset(0f, -0.16f))
        scope.drawPath(body, IslandPalette.Robber)
        scope.drawPath(body, IslandPalette.Cream, style = Stroke(0.025f * unit))
        scope.drawCircle(IslandPalette.Robber, 0.1f * unit, head)
        scope.drawCircle(IslandPalette.Cream, 0.1f * unit, head, style = Stroke(0.025f * unit))
        scope.drawLine(
            IslandPalette.Hot,
            head + Offset(-0.07f * unit, 0f),
            head + Offset(0.07f * unit, 0f),
            0.03f * unit,
        )
    }

    private fun port(anchor: PortAnchor, type: PortType) {
        val (a, b) = geometry.edgeEnds[anchor.edge]
        listOf(a, b).forEach { v ->
            scope.drawLine(IslandPalette.Pier, at(anchor.at), at(geometry.vertices[v]), 0.06f * unit, StrokeCap.Round)
        }
        val r = BoardGeometry.PORT_RADIUS * unit
        scope.drawCircle(IslandPalette.Cream, r, at(anchor.at))
        scope.drawCircle(IslandPalette.port(type), r, at(anchor.at), style = Stroke(0.08f * unit))
        val label = if (type == PortType.GENERIC) "3:1" else "2:1"
        text(label, at(anchor.at), 0.22f * unit, IslandPalette.Ink, bold = true)
    }

    private fun road(edge: Int, color: Color) {
        val (a, b) = shortened(edge)
        scope.drawLine(IslandPalette.Ink, a, b, 0.2f * unit, StrokeCap.Round)
        scope.drawLine(color, a, b, 0.13f * unit, StrokeCap.Round)
    }

    private fun shortened(edge: Int): Pair<Offset, Offset> {
        val (va, vb) = geometry.edgeEnds[edge]
        val a = geometry.vertices[va]
        val b = geometry.vertices[vb]
        val d = (b - a) * 0.16f
        return at(a + d) to at(b - d)
    }

    private fun building(vertex: Int, color: Color, kind: BuildingKind) {
        val c = geometry.vertices.getOrNull(vertex) ?: return
        val s = if (kind == BuildingKind.CITY) 0.3f else 0.22f
        val outline = Path().apply {
            val pts = if (kind == BuildingKind.CITY) CITY else HOUSE
            pts.forEachIndexed { i, (x, y) ->
                val p = at(c + Offset(x * s, y * s))
                if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y)
            }
            close()
        }
        scope.drawPath(outline, color)
        scope.drawPath(outline, IslandPalette.Ink, style = Stroke(0.04f * unit))
    }

    private fun vertexTarget(vertex: Int, selected: Boolean) {
        val c = at(geometry.vertices[vertex])
        if (selected) {
            scope.drawCircle(IslandPalette.Highlight, 0.24f * unit, c)
            scope.drawCircle(IslandPalette.Ink, 0.24f * unit, c, style = Stroke(0.05f * unit))
        } else {
            scope.drawCircle(Color.White.copy(alpha = 0.8f), 0.14f * unit, c)
            scope.drawCircle(IslandPalette.Highlight, 0.14f * unit, c, style = Stroke(0.05f * unit))
        }
    }

    private fun edgeTarget(edge: Int, selected: Boolean) {
        val (a, b) = shortened(edge)
        if (selected) {
            scope.drawLine(IslandPalette.Ink, a, b, 0.24f * unit, StrokeCap.Round)
            scope.drawLine(IslandPalette.Highlight, a, b, 0.17f * unit, StrokeCap.Round)
        } else {
            scope.drawLine(IslandPalette.Ink.copy(alpha = 0.5f), a, b, 0.16f * unit, StrokeCap.Round)
            scope.drawLine(IslandPalette.Highlight, a, b, 0.09f * unit, StrokeCap.Round)
        }
    }

    private fun hexTarget(hex: Int, selected: Boolean) {
        val path = hexPath(hex, 0.9f)
        if (selected) scope.drawPath(path, IslandPalette.Highlight.copy(alpha = 0.35f))
        scope.drawPath(
            path,
            IslandPalette.Highlight,
            style = Stroke(width = (if (selected) 0.1f else 0.05f) * unit),
        )
    }

    private fun text(value: String, center: Offset, sizePx: Float, color: Color, bold: Boolean) {
        val style = with(scope) {
            TextStyle(
                color = color,
                fontSize = sizePx.toSp(),
                fontWeight = if (bold) FontWeight.Bold else FontWeight.SemiBold,
            )
        }
        val layout = measurer.measure(value, style)
        val topLeft = center - Offset(layout.size.width / 2f, layout.size.height / 2f)
        scope.drawText(layout, topLeft = topLeft)
    }

    private companion object {
        const val HOT_LOW = 6
        const val HOT_HIGH = 8
        const val SEVEN = 7
        const val PIPS = 6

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
