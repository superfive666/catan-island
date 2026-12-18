package io.github.superfive666.catanisland.ui.game.board

import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.Terrain

/**
 * How each terrain's photo is laid on its tiles. The photos are graded apart offline (research/assets/05-art,
 * tools/process.py) in hue, lightness and grain, so here only the scale differs: the hills' bricks are scaled up
 * until a tile holds a handful of courses, which keeps the bond readable at table size; the pasture stays a fine lawn.
 */
internal object TerrainLook {
    /** World units one copy of the default terrain photo spans. */
    private const val SPAN = 2.2f

    fun span(t: Terrain): Float = when (t) {
        Terrain.HILLS -> 3.0f
        Terrain.PASTURE -> 1.7f
        else -> SPAN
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
