package io.github.superfive666.catanisland.ui.game.board

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import io.github.superfive666.catanisland.data.net.PortType
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.Terrain
import io.github.superfive666.catanisland.ui.art.ArtAsset
import io.github.superfive666.catanisland.ui.art.LocalArtQuality
import io.github.superfive666.catanisland.ui.art.cardAsset
import io.github.superfive666.catanisland.ui.art.rememberArtSet

/**
 * The decoded textures the island painter uses, by asset; anything still decoding is missing and the painter draws
 * that part in flat colour (so the first frame, previews and tests never wait on a decode).
 */
class BoardArt(private val images: Map<ArtAsset, ImageBitmap>) {
    operator fun get(asset: ArtAsset): ImageBitmap? = images[asset]

    /** [t]'s ground texture. */
    fun terrain(t: Terrain): ImageBitmap? = terrainAsset(t)?.let(images::get)

    /** The card photo shown on a resource port's flag. */
    fun port(p: PortType): ImageBitmap? = portResource(p)?.let(::cardAsset)?.let(images::get)

    companion object {
        val Empty = BoardArt(emptyMap())

        /** The ground texture of [t] (none for an unknown terrain). */
        fun terrainAsset(t: Terrain): ArtAsset? = when (t) {
            Terrain.FOREST -> ArtAsset.TERRAIN_FOREST
            Terrain.PASTURE -> ArtAsset.TERRAIN_PASTURE
            Terrain.FIELDS -> ArtAsset.TERRAIN_FIELDS
            Terrain.HILLS -> ArtAsset.TERRAIN_HILLS
            Terrain.MOUNTAINS -> ArtAsset.TERRAIN_MOUNTAINS
            Terrain.DESERT -> ArtAsset.TERRAIN_DESERT
            Terrain.UNKNOWN -> null
        }

        /** The resource a port trades at 2:1 (none for a 3:1 port). */
        fun portResource(p: PortType): Resource? = when (p) {
            PortType.BRICK -> Resource.BRICK
            PortType.LUMBER -> Resource.LUMBER
            PortType.WOOL -> Resource.WOOL
            PortType.GRAIN -> Resource.GRAIN
            PortType.ORE -> Resource.ORE
            PortType.GENERIC, PortType.UNKNOWN -> null
        }
    }
}

/** Small art (tokens, jetty, flags) is decoded for this many dp: crisp up to the 3x zoom. */
private val DETAIL = 96.dp

/**
 * Decodes the island's textures: terrain at the quality tier's size (1024 or 512 px), the rest at what they can
 * show at full zoom. Decoding runs off the main thread; the map fills in as textures arrive.
 */
@Composable
fun rememberBoardArt(): BoardArt {
    val quality = LocalArtQuality.current
    val detail = with(LocalDensity.current) { DETAIL.roundToPx() }
    val targets = remember(quality, detail) {
        buildMap {
            Terrain.entries.mapNotNull(BoardArt::terrainAsset).forEach { put(it, quality.terrainPx) }
            put(ArtAsset.SEA_SHALLOW, quality.terrainPx / 2)
            put(ArtAsset.TOKEN_WOOD, detail * 2)
            put(ArtAsset.PORT_PLANKS, detail * 2)
            put(ArtAsset.PORT_ROPE, detail)
            put(ArtAsset.UI_WALNUT, detail * 2)
            put(ArtAsset.UI_PARCHMENT, detail * 2)
            Resource.entries.mapNotNull(::cardAsset).forEach { put(it, detail) }
        }
    }
    val images by rememberArtSet(targets)
    return remember(images) { BoardArt(images) }
}
