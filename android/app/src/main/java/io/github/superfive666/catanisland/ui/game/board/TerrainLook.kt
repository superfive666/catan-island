package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ColorMatrix
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.Terrain

/**
 * How each terrain's photo is laid on its tiles. The forest photo is moss seen from above: scaled up until its
 * clumps are the size of tree crowns and given hard contrast, it reads as a canopy with dark gaps; the pasture
 * stays a fine, brighter, yellower lawn, so the two greens never look like the same carpet.
 */
internal object TerrainLook {
    /** World units one copy of the default terrain photo spans. */
    private const val SPAN = 2.2f

    private val Canopy = ColorFilter.colorMatrix(
        ColorMatrix(
            floatArrayOf(
                1.45f, 0f, 0f, 0f, -30f,
                0f, 1.5f, 0f, 0f, -26f,
                0f, 0f, 1.3f, 0f, -30f,
                0f, 0f, 0f, 1f, 0f,
            ),
        ),
    )

    private val Meadow = ColorFilter.colorMatrix(
        ColorMatrix(
            floatArrayOf(
                1.14f, 0f, 0f, 0f, 26f,
                0f, 1.12f, 0f, 0f, 20f,
                0f, 0f, 0.9f, 0f, 0f,
                0f, 0f, 0f, 1f, 0f,
            ),
        ),
    )

    fun span(t: Terrain): Float = when (t) {
        Terrain.FOREST -> 5.2f
        Terrain.PASTURE -> 1.7f
        else -> SPAN
    }

    fun filter(t: Terrain): ColorFilter? = when (t) {
        Terrain.FOREST -> Canopy
        Terrain.PASTURE -> Meadow
        else -> null
    }

    /** The resource [t] produces (GAME-RULES §2.2), for its stamp; none for the desert. */
    fun resource(t: Terrain): Resource? = when (t) {
        Terrain.HILLS -> Resource.BRICK
        Terrain.FOREST -> Resource.LUMBER
        Terrain.PASTURE -> Resource.WOOL
        Terrain.FIELDS -> Resource.GRAIN
        Terrain.MOUNTAINS -> Resource.ORE
        Terrain.DESERT, Terrain.UNKNOWN -> null
    }
}
