package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.ui.graphics.Color
import io.github.superfive666.catanisland.data.net.PortType
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.Terrain

/**
 * CatIsland's own table art: flat terrain colours with simple glyphs, nothing traced from the official game
 * (research/README.md, IP note). Seat colours stay distinguishable on every terrain thanks to an ink outline.
 */
object IslandPalette {
    val Sea = Color(0xFF0B4F6C)
    val Shallows = Color(0xFF2A7F9E)
    val Ink = Color(0xFF1D2A30)
    val Cream = Color(0xFFFFF6DE)
    val Highlight = Color(0xFFFFD45C)
    val Hot = Color(0xFFC62828)
    val Robber = Color(0xFF26232E)
    val Pier = Color(0xFF8D6E4A)

    /**
     * Terrain fill, matching the graded photos (research/assets/05-art, tools/process.py): timber brown, brick red,
     * meadow green, cold rock grey, wheat gold, pale sand. Lightness climbs in the same order as the photos (timber
     * darkest, sand lightest), so the fills stay apart in greyscale and to red-green colour-blind players too.
     */
    fun terrain(t: Terrain): Color = when (t) {
        Terrain.HILLS -> Color(0xFFB8432B)
        Terrain.FOREST -> Color(0xFF5C3B20)
        Terrain.PASTURE -> Color(0xFF6FAA30)
        Terrain.FIELDS -> Color(0xFFE3B841)
        Terrain.MOUNTAINS -> Color(0xFFA3AAB4)
        Terrain.DESERT -> Color(0xFFEADCB8)
        Terrain.UNKNOWN -> Color(0xFFB0B0B0)
    }

    /** A resource's colour: the terrain that yields it. */
    fun resource(r: Resource): Color = when (r) {
        Resource.BRICK -> terrain(Terrain.HILLS)
        Resource.LUMBER -> terrain(Terrain.FOREST)
        Resource.WOOL -> terrain(Terrain.PASTURE)
        Resource.GRAIN -> terrain(Terrain.FIELDS)
        Resource.ORE -> terrain(Terrain.MOUNTAINS)
        Resource.UNKNOWN -> terrain(Terrain.UNKNOWN)
    }

    /** A port's accent: its resource, or cream for a 3:1 port. */
    fun port(p: PortType): Color = when (p) {
        PortType.BRICK -> resource(Resource.BRICK)
        PortType.LUMBER -> resource(Resource.LUMBER)
        PortType.WOOL -> resource(Resource.WOOL)
        PortType.GRAIN -> resource(Resource.GRAIN)
        PortType.ORE -> resource(Resource.ORE)
        PortType.GENERIC, PortType.UNKNOWN -> Cream
    }

    private val seats = listOf(
        Color(0xFFE4572E), // coral
        Color(0xFF2D6CDF), // azure
        Color(0xFFF5F3EA), // shell white
        Color(0xFF8B4FCF), // violet
    )

    /** Piece colour of [seat]. */
    fun seat(seat: Int): Color = seats.getOrElse(seat) { Color.Gray }
}
