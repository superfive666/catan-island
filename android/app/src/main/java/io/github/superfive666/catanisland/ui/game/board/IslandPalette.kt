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

    /** Terrain fill. */
    fun terrain(t: Terrain): Color = when (t) {
        Terrain.HILLS -> Color(0xFFC8643B)
        Terrain.FOREST -> Color(0xFF2F6B3A)
        Terrain.PASTURE -> Color(0xFF8CC35A)
        Terrain.FIELDS -> Color(0xFFE3B841)
        Terrain.MOUNTAINS -> Color(0xFF8A8F98)
        Terrain.DESERT -> Color(0xFFE8D7A8)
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
