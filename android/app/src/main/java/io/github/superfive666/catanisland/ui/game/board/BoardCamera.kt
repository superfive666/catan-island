package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.ui.geometry.Offset
import io.github.superfive666.catanisland.ui.art.Vec3

/**
 * The one camera and key light the island is seen under, in world axes (x east, y south, z up; one hex radius per
 * unit). The table is drawn flat, and height lifts a point up the screen and a little to the left: the camera looks
 * down from the front and slightly from the right, so solids show their top, their near (south) side and their right
 * (east) side, like the dice. The key light is high at the top left, the light baked into every texture.
 */
internal object BoardCamera {
    /** Where one world unit of height moves a point on screen, in world units. */
    val Rise = Offset(-0.24f, -0.66f)

    /** Toward the viewer. */
    val View = Vec3(0.24f, 0.66f, 1f).unit()

    /** Toward the key light. */
    val Light = Vec3(-0.6f, -0.3f, 0.75f).unit()

    /** Halfway between the light and the viewer: where lacquer shows its highlight. */
    val Half = (Light + View).unit()

    /** [p] on the flat table plane the projection draws (before the screen transform). */
    fun flat(p: Vec3): Offset = Offset(p.x, p.y) + Rise * p.z

    /** Where the key light casts [p]'s shadow on the table. */
    fun shadowOf(p: Vec3): Vec3 = Vec3(p.x - Light.x / Light.z * p.z, p.y - Light.y / Light.z * p.z, 0f)
}

/** The convex hull of [points] (monotone chain), counter-clockwise on screen. */
internal fun convexHull(points: List<Offset>): List<Offset> {
    val sorted = points.distinct().sortedWith(compareBy({ it.x }, { it.y }))
    if (sorted.size < 3) return sorted
    fun cross(o: Offset, a: Offset, b: Offset) = (a.x - o.x) * (b.y - o.y) - (a.y - o.y) * (b.x - o.x)
    val lower = mutableListOf<Offset>()
    sorted.forEach { p ->
        while (lower.size >= 2 && cross(lower[lower.size - 2], lower.last(), p) <= 0f) lower.removeAt(lower.lastIndex)
        lower += p
    }
    val upper = mutableListOf<Offset>()
    sorted.asReversed().forEach { p ->
        while (upper.size >= 2 && cross(upper[upper.size - 2], upper.last(), p) <= 0f) upper.removeAt(upper.lastIndex)
        upper += p
    }
    return lower.dropLast(1) + upper.dropLast(1)
}
