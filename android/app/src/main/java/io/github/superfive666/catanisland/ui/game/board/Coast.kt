package io.github.superfive666.catanisland.ui.game.board

import android.graphics.PathMeasure
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.PathOperation
import androidx.compose.ui.graphics.asAndroidPath
import java.util.WeakHashMap
import kotlin.math.sin

/**
 * Natural shorelines around an island: the outline of its tiles grown outward, with the hexagon's corners worn round
 * and the line pushed in and out by layered waves of different lengths, so beaches, wet sand, surf and the shallows'
 * edge never trace the tiles' geometry. Lines are in world units and depend only on the board, so they are built
 * once per [BoardGeometry] and reused every frame.
 */
internal class Coast private constructor(private val geometry: BoardGeometry) {
    private val lines = HashMap<Triple<Float, Float, Int>, List<Offset>>()

    /** The shore [inflate] hex radii out from the tiles' centres, wandering up to [wobble] either way ([seed]). */
    fun line(inflate: Float, wobble: Float, seed: Int): List<Offset> =
        lines.getOrPut(Triple(inflate, wobble, seed)) { build(inflate, wobble, seed) }

    private fun build(inflate: Float, wobble: Float, seed: Int): List<Offset> {
        val outline = geometry.hexCenters.indices.map { hex ->
            val c = geometry.hexCenters[hex]
            Path().apply {
                geometry.hexCorners[hex].forEachIndexed { i, v ->
                    val p = (c + (geometry.vertices[v] - c) * inflate) * PRECISION
                    if (i == 0) moveTo(p.x, p.y) else lineTo(p.x, p.y)
                }
                close()
            }
        }.reduce { acc, p -> Path().apply { op(acc, p, PathOperation.Union) } }
        val ring = smooth(smooth(sample(outline)))
        return displace(ring, wobble, seed)
    }

    /** Evenly spaced points along the longest contour of [path] (the outer shore), back in world units. */
    private fun sample(path: Path): List<Offset> {
        val measure = PathMeasure(path.asAndroidPath(), true)
        var best: List<Offset> = emptyList()
        var bestLength = 0f
        do {
            val length = measure.length
            if (length > bestLength) {
                val n = (length / (STEP * PRECISION)).toInt().coerceAtLeast(MIN_POINTS)
                val xy = FloatArray(2)
                best = List(n) { i ->
                    measure.getPosTan(length * i / n, xy, null)
                    Offset(xy[0], xy[1]) / PRECISION
                }
                bestLength = length
            }
        } while (measure.nextContour())
        return best
    }

    /** A moving average around the closed [ring]: wears the hexagons' corners round. */
    private fun smooth(ring: List<Offset>): List<Offset> = List(ring.size) { i ->
        var sum = Offset.Zero
        for (d in -SMOOTH..SMOOTH) sum += ring[Math.floorMod(i + d, ring.size)]
        sum / (2 * SMOOTH + 1f)
    }

    /** Pushes each point of [ring] along its outward normal by a sum of three waves along the shore. */
    private fun displace(ring: List<Offset>, wobble: Float, seed: Int): List<Offset> {
        val area = ring.indices.sumOf { i ->
            val a = ring[i]
            val b = ring[(i + 1) % ring.size]
            (a.x * b.y - b.x * a.y).toDouble()
        }
        val outward = if (area > 0) -1f else 1f
        var s = 0f
        return ring.mapIndexed { i, p ->
            val prev = ring[Math.floorMod(i - 1, ring.size)]
            val next = ring[(i + 1) % ring.size]
            val t = (next - prev).let { it / it.getDistance() }
            if (i > 0) s += (p - prev).getDistance()
            val k = seed * 1.7f
            val wave = 0.55f * sin(s * 2.3f + k) + 0.3f * sin(s * 5.9f + 2.1f * k) + 0.15f * sin(s * 13.1f + 3.7f * k)
            p + Offset(-t.y, t.x) * (outward * wobble * wave)
        }
    }

    companion object {
        /** Path ops run in hundredths of a world unit, where their tolerances are fine enough for a smooth shore. */
        private const val PRECISION = 100f
        private const val STEP = 0.04f
        private const val MIN_POINTS = 24
        private const val SMOOTH = 4

        private val cache = WeakHashMap<BoardGeometry, Coast>()

        /** The shorelines of [geometry] (drawing runs on the main thread only). */
        fun of(geometry: BoardGeometry): Coast = cache.getOrPut(geometry) { Coast(geometry) }
    }
}
