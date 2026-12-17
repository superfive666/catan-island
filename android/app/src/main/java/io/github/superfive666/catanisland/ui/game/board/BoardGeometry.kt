package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.geometry.Size
import io.github.superfive666.catanisland.data.net.Island
import kotlin.math.max
import kotlin.math.min
import kotlin.math.sqrt

/**
 * The island in world units: hex circumradius 1, +y down. Built from `island.json`'s integer lattice (x in units of
 * sqrt(3)/2, y in units of 1/2), so the client computes no topology of its own: ids, corners and sides all come from
 * the contract tables.
 */
class BoardGeometry(island: Island) {
    /** Hex centres by hex id. */
    val hexCenters: List<Offset> = island.hexes.sortedBy { it.id }.map { lattice(it.x, it.y) }

    /** Each hex's corner vertex ids, N, NE, SE, S, SW, NW. */
    val hexCorners: List<List<Int>> = island.hexes.sortedBy { it.id }.map { it.vertices }

    /** Vertex positions by vertex id. */
    val vertices: List<Offset> = island.vertices.sortedBy { it.id }.map { lattice(it.x, it.y) }

    /** Each edge's two vertex ids, by edge id. */
    val edgeEnds: List<Pair<Int, Int>> = island.edges.sortedBy { it.id }.map { it.vertices[0] to it.vertices[1] }

    /** Port markers out at sea, by port slot id. */
    val ports: List<PortAnchor> = island.portSlots.sortedBy { it.id }.map { slot ->
        val mid = edgeMid(slot.edge)
        val out = mid - hexCenters[slot.hex]
        val unit = out / out.getDistance()
        PortAnchor(slot.id, slot.edge, mid + unit * PORT_OUT)
    }

    /** Each port slot's two corners (by slot id): a building on either may use the port. */
    val portCorners: List<Pair<Int, Int>> = ports.map { edgeEnds[it.edge] }

    /**
     * Everything drawn: the vertices and the ports, each a jetty head with a pennant flying above it and to one
     * side ([PORT_RADIUS] across, [FLAG_RISE] up).
     */
    val bounds: Rect = Rect(
        min(vertices.minOf { it.x }, ports.minOf { it.at.x } - PORT_RADIUS),
        min(vertices.minOf { it.y }, ports.minOf { it.at.y } - FLAG_RISE),
        max(vertices.maxOf { it.x }, ports.maxOf { it.at.x } + PORT_RADIUS),
        max(vertices.maxOf { it.y }, ports.maxOf { it.at.y } + PORT_DROP),
    )

    /** Midpoint of [edge]. */
    fun edgeMid(edge: Int): Offset {
        val (a, b) = edgeEnds[edge]
        return (vertices[a] + vertices[b]) / 2f
    }

    companion object {
        /** How far a port marker sits beyond its edge's midpoint. */
        const val PORT_OUT = 0.62f

        /** Half the width a port takes beside its jetty head (the pennant flies out to one side). */
        const val PORT_RADIUS = 0.98f

        /** How far a port's pennant rises above its jetty head. */
        const val FLAG_RISE = 0.72f

        /** How far a port's piles reach below its jetty head. */
        const val PORT_DROP = 0.3f

        private val HALF_SQRT3 = sqrt(3f) / 2f

        private fun lattice(x: Int, y: Int) = Offset(x * HALF_SQRT3, y / 2f)
    }
}

/** A port marker: slot [slot] on [edge], drawn at [at]. */
data class PortAnchor(val slot: Int, val edge: Int, val at: Offset)

/**
 * The user's zoom and pan over the fitted board. [zoom] 1 is the whole island fitted to the canvas, where no pan is
 * possible; zoomed in, the pan is clamped so the island never leaves the view.
 */
data class Viewport(val zoom: Float = 1f, val pan: Offset = Offset.Zero) {
    /** Applies one gesture step: scale by [factor] around [centroid], then move by [panDelta] (screen pixels). */
    fun transformed(centroid: Offset, panDelta: Offset, factor: Float, size: Size): Viewport {
        val newZoom = (zoom * factor).coerceIn(MIN_ZOOM, MAX_ZOOM)
        val center = size.center()
        // Keep the fitted point under the fingers where it is, then follow the fingers' movement.
        val anchored = (centroid - center - pan) / zoom
        val newPan = centroid - center - anchored * newZoom + panDelta
        return Viewport(newZoom, clampPan(newPan, newZoom, size))
    }

    /** Fitted-canvas point -> screen point. */
    fun toScreen(fitted: Offset, size: Size): Offset = (fitted - size.center()) * zoom + size.center() + pan

    /** Screen point -> fitted-canvas point. */
    fun toFitted(screen: Offset, size: Size): Offset = (screen - size.center() - pan) / zoom + size.center()

    companion object {
        const val MIN_ZOOM = 1f
        const val MAX_ZOOM = 3f

        private fun clampPan(pan: Offset, zoom: Float, size: Size): Offset {
            val maxX = (zoom - 1f) * size.width / 2f
            val maxY = (zoom - 1f) * size.height / 2f
            return Offset(pan.x.coerceIn(-maxX, maxX), pan.y.coerceIn(-maxY, maxY))
        }
    }
}

/**
 * World <-> screen for one canvas [size]: the island's [bounds] fitted (centred, aspect kept, [paddingPx] margin)
 * and then the user's [viewport] applied.
 */
class BoardProjection(bounds: Rect, val size: Size, val viewport: Viewport = Viewport(), paddingPx: Float = 0f) {
    private val fitScale: Float = min(
        max(size.width - 2 * paddingPx, 1f) / bounds.width,
        max(size.height - 2 * paddingPx, 1f) / bounds.height,
    )
    private val fitOffset: Offset = size.center() - bounds.center * fitScale

    /** Screen pixels per world unit (one hex radius). */
    val scale: Float get() = fitScale * viewport.zoom

    /** World -> screen. */
    fun toScreen(world: Offset): Offset = viewport.toScreen(world * fitScale + fitOffset, size)

    /** Screen -> world. */
    fun toWorld(screen: Offset): Offset = (viewport.toFitted(screen, size) - fitOffset) / fitScale
}

/** Tap -> target, among the legal targets only (a tap can never pick something the server would refuse). */
object BoardHit {
    /** A hex counts as hit when the tap is within this distance of its centre (just under the circumradius). */
    private const val HEX_INNER = 0.95f

    /** The candidate vertex nearest to [world], if within [radius] world units. */
    fun vertex(geometry: BoardGeometry, candidates: Collection<Int>, world: Offset, radius: Float): Int? =
        nearest(candidates, radius) { (geometry.vertices[it] - world).getDistance() }

    /** The candidate edge (as a segment) nearest to [world], if within [radius] world units. */
    fun edge(geometry: BoardGeometry, candidates: Collection<Int>, world: Offset, radius: Float): Int? =
        nearest(candidates, radius) { e ->
            val (a, b) = geometry.edgeEnds[e]
            segmentDistance(world, geometry.vertices[a], geometry.vertices[b])
        }

    /** The candidate hex whose centre is nearest to [world], if the tap is inside it or within [radius]. */
    fun hex(geometry: BoardGeometry, candidates: Collection<Int>, world: Offset, radius: Float): Int? =
        nearest(candidates, max(HEX_INNER, radius)) { (geometry.hexCenters[it] - world).getDistance() }

    /** Distance from [p] to the segment [a]-[b]. */
    fun segmentDistance(p: Offset, a: Offset, b: Offset): Float {
        val ab = b - a
        val lengthSq = ab.x * ab.x + ab.y * ab.y
        if (lengthSq == 0f) return (p - a).getDistance()
        val t = (((p - a).x * ab.x + (p - a).y * ab.y) / lengthSq).coerceIn(0f, 1f)
        return (p - (a + ab * t)).getDistance()
    }

    private inline fun nearest(candidates: Collection<Int>, radius: Float, distance: (Int) -> Float): Int? =
        candidates.map { it to distance(it) }.filter { it.second <= radius }.minByOrNull { it.second }?.first
}

private fun Size.center(): Offset = Offset(width / 2f, height / 2f)
