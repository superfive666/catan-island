package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.testing.FakeGame
import io.github.superfive666.catanisland.ui.game.Pick
import io.github.superfive666.catanisland.ui.game.Target
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.sin
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Board geometry from the contract's lattice, the fit / zoom / pan projection, and tap -> target hit testing on the
 * design-floor canvas: an iPhone SE-class landscape phone (667 x 375 dp) minus the seat rail, the dock and the banner,
 * at 2x.
 */
class BoardGeometryTest {
    private val island = FakeGame.island()
    private val geometry = BoardGeometry(island)

    // The island's canvas on the floor phone: minus the seat rail, the dock and the banner's space above the board.
    private val canvas = Size((667f - 116f - 212f) * DENSITY, (375f - 46f) * DENSITY)
    private val touchPx = TOUCH_DP * DENSITY
    private val fitted = BoardProjection(geometry.bounds, canvas, Viewport(), paddingPx = 6f * DENSITY)

    @Test
    fun latticeMatchesTheContractTopology() {
        assertEquals(19, geometry.hexCenters.size)
        assertEquals(54, geometry.vertices.size)
        assertEquals(72, geometry.edgeEnds.size)
        assertEquals(9, geometry.ports.size)
        geometry.hexCenters.forEachIndexed { hex, c ->
            val corners = geometry.hexCorners[hex].map { geometry.vertices[it] }
            corners.forEach { assertEquals("hex $hex corner radius", 1f, (it - c).getDistance(), EPS) }
            // Corners are listed N first, then clockwise (y down): N is straight above the centre.
            assertEquals(c.x, corners[0].x, EPS)
            assertEquals(c.y - 1f, corners[0].y, EPS)
            assertTrue(corners[1].x > c.x)
        }
        geometry.edgeEnds.forEach { (a, b) ->
            assertEquals(1f, (geometry.vertices[a] - geometry.vertices[b]).getDistance(), EPS)
        }
    }

    @Test
    fun portsSitOutAtSeaBeyondTheirCoastalEdge() {
        island.portSlots.forEach { slot ->
            val anchor = geometry.ports[slot.id].at
            val fromHex = (anchor - geometry.hexCenters[slot.hex]).getDistance()
            assertEquals(HALF_SQRT3 + BoardGeometry.PORT_OUT, fromHex, EPS)
            geometry.hexCenters.forEach { assertTrue((anchor - it).getDistance() > 1f) }
        }
    }

    @Test
    fun fitKeepsTheWholeIslandOnTheCanvas_andHexesReadableOnTheSmallestPhone() {
        val corners = listOf(geometry.bounds.topLeft, geometry.bounds.bottomRight).map(fitted::toScreen)
        corners.forEach {
            assertTrue(it.x in 0f..canvas.width && it.y in 0f..canvas.height)
        }
        // One hex radius (= vertex spacing) is at least 28 dp at fit (32.7 dp here): settlement corners obey the
        // distance rule, so legal ones are >= 1.73 radii (48+ dp) apart before any zoom.
        assertTrue("scale ${fitted.scale / DENSITY} dp", fitted.scale / DENSITY >= 28f)
    }

    @Test
    fun projectionRoundTrips_atFitAndZoomedAndPanned() {
        val zoomed = BoardProjection(
            geometry.bounds,
            canvas,
            Viewport().transformed(Offset(200f, 300f), Offset(-40f, 25f), 2.4f, canvas),
            6f * DENSITY,
        )
        listOf(fitted, zoomed).forEach { p ->
            geometry.vertices.forEach { v ->
                val back = p.toWorld(p.toScreen(v))
                assertEquals(v.x, back.x, EPS)
                assertEquals(v.y, back.y, EPS)
            }
        }
        assertEquals(fitted.scale * 2.4f, zoomed.scale, 1e-3f)
    }

    @Test
    fun pinchZoomsAroundTheFingers_clampedTo1to3_andPanStaysOnTheIsland() {
        val centroid = Offset(150f, 500f)
        val before = Viewport()
        val after = before.transformed(centroid, Offset.Zero, 2f, canvas)
        // The fitted point under the fingers stays under them.
        val under = before.toFitted(centroid, canvas)
        val now = after.toScreen(under, canvas)
        assertEquals(centroid.x, now.x, 0.01f)
        assertEquals(centroid.y, now.y, 0.01f)

        assertEquals(Viewport.MAX_ZOOM, after.transformed(centroid, Offset.Zero, 10f, canvas).zoom, EPS)
        assertEquals(Viewport.MIN_ZOOM, after.transformed(centroid, Offset.Zero, 0.01f, canvas).zoom, EPS)
        // At zoom 1 the island fits exactly: no pan.
        assertEquals(0f, before.transformed(centroid, Offset(300f, -300f), 1f, canvas).pan.getDistance(), EPS)
        // Zoomed, a huge drag stops where the island's edge meets the canvas edge.
        val dragged = after.transformed(centroid, Offset(10_000f, 10_000f), 1f, canvas)
        assertEquals(canvas.width / 2f, dragged.pan.x, 0.01f)
        assertEquals(canvas.height / 2f, dragged.pan.y, 0.01f)
    }

    @Test
    fun everyVertex_isPickedFromAnywhereWithinHalfTheSpacing_evenWithAllVerticesLegal() {
        val all = geometry.vertices.indices.toSet()
        val pick = Pick.Vertices(ActionType.PLACE_SETTLEMENT, all)
        geometry.vertices.forEachIndexed { id, v ->
            around(v, 0.49f).forEach { world ->
                assertEquals(
                    "vertex $id",
                    Target.Vertex(id),
                    pickAt(geometry, pick, fitted, fitted.toScreen(world), touchPx),
                )
            }
        }
    }

    @Test
    fun everyEdge_isPickedAroundItsMidpoint_evenWithAllEdgesLegal() {
        val pick = Pick.Edges(ActionType.PLACE_ROAD, geometry.edgeEnds.indices.toSet())
        geometry.edgeEnds.indices.forEach { id ->
            around(geometry.edgeMid(id), 0.35f).forEach { world ->
                assertEquals(
                    "edge $id",
                    Target.Edge(id),
                    pickAt(geometry, pick, fitted, fitted.toScreen(world), touchPx),
                )
            }
        }
    }

    @Test
    fun onlyLegalTargetsAreEverPicked_theNearestWins() {
        // Corner 18 is the north corner of the centre hex; its neighbours are 1 radius away.
        val v = 18
        val neighbour = island.vertices[v].vertices.first()
        val nearNeighbour = geometry.vertices[neighbour] + (geometry.vertices[v] - geometry.vertices[neighbour]) * 0.2f
        val onlyV = Pick.Vertices(ActionType.PLACE_SETTLEMENT, setOf(v))
        // The tap is much closer to the (illegal) neighbour, yet only the legal corner can be picked.
        assertEquals(Target.Vertex(v), pickAt(geometry, onlyV, fitted, fitted.toScreen(nearNeighbour), touchPx))
        val both = Pick.Vertices(ActionType.PLACE_SETTLEMENT, setOf(v, neighbour))
        assertEquals(Target.Vertex(neighbour), pickAt(geometry, both, fitted, fitted.toScreen(nearNeighbour), touchPx))
        assertNull(pickAt(geometry, Pick.None, fitted, fitted.toScreen(nearNeighbour), touchPx))
        // A tap far from every legal target picks nothing (no accidental selections from a stray touch).
        val far = geometry.vertices[v] + Offset(0f, 3f)
        assertNull(pickAt(geometry, onlyV, fitted, fitted.toScreen(far), touchPx))
    }

    @Test
    fun zoomShrinksTheFinger_inWorldUnits_forCrowdedSpots() {
        val v = 18
        val pick = Pick.Vertices(ActionType.PLACE_SETTLEMENT, setOf(v))
        val radiusAtFit = touchPx / fitted.scale
        val tap = geometry.vertices[v] + Offset(radiusAtFit * 0.6f, 0f)
        assertEquals(Target.Vertex(v), pickAt(geometry, pick, fitted, fitted.toScreen(tap), touchPx))

        val zoomed = BoardProjection(
            geometry.bounds,
            canvas,
            Viewport().transformed(fitted.toScreen(geometry.vertices[v]), Offset.Zero, 3f, canvas),
            6f * DENSITY,
        )
        assertNull(pickAt(geometry, pick, zoomed, zoomed.toScreen(tap), touchPx))
        // ...while the corner itself is still hit exactly where it is drawn under zoom and pan.
        assertEquals(Target.Vertex(v), pickAt(geometry, pick, zoomed, zoomed.toScreen(geometry.vertices[v]), touchPx))
    }

    @Test
    fun robberHexes_hitInsideTheTile_notOnTheCurrentRobberHex() {
        val legal = (0 until 19).filter { it != 9 }.associateWith { emptyList<Int>() }
        val pick = Pick.RobberHexes(legal)
        geometry.hexCenters.forEachIndexed { hex, c ->
            val tap = fitted.toScreen(c + Offset(0.5f, 0.3f))
            val expected = if (hex == 9) null else Target.Hex(hex)
            assertEquals("hex $hex", expected, pickAt(geometry, pick, fitted, tap, touchPx))
        }
    }

    @Test
    fun segmentDistance_measuresToTheClosestPointOfTheSegment() {
        val a = Offset(0f, 0f)
        val b = Offset(2f, 0f)
        assertEquals(1f, BoardHit.segmentDistance(Offset(1f, 1f), a, b), EPS)
        assertEquals(1f, BoardHit.segmentDistance(Offset(3f, 0f), a, b), EPS)
        assertEquals(abs(-1f), BoardHit.segmentDistance(Offset(-1f, 0f), a, b), EPS)
        assertEquals(5f, BoardHit.segmentDistance(Offset(3f, 4f), a, a), EPS)
    }

    /** [center] and 8 points at [r] around it. */
    private fun around(center: Offset, r: Float): List<Offset> = listOf(center) + (0 until 8).map { i ->
        val angle = i * PI / 4
        center + Offset((cos(angle) * r).toFloat(), (sin(angle) * r).toFloat())
    }

    private companion object {
        const val DENSITY = 2f
        const val TOUCH_DP = 28f
        const val EPS = 1e-4f
        const val HALF_SQRT3 = 0.8660254f
    }
}
