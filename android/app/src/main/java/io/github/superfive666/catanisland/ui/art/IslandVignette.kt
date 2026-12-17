package io.github.superfive666.catanisland.ui.art

import androidx.compose.foundation.Canvas
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.ImageShader
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.graphics.ShaderBrush
import androidx.compose.ui.graphics.TileMode
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.withTransform
import io.github.superfive666.catanisland.data.net.Terrain
import io.github.superfive666.catanisland.ui.game.board.TerrainLook
import kotlin.math.cos
import kotlin.math.min
import kotlin.math.sin
import kotlin.math.sqrt

/** A seven-tile miniature, centre first then the ring; a fixed decorative layout, not a game board. */
private val VIGNETTE = listOf(
    Triple(0, 0, ArtAsset.TERRAIN_FIELDS),
    Triple(1, -1, ArtAsset.TERRAIN_FOREST),
    Triple(0, -1, ArtAsset.TERRAIN_MOUNTAINS),
    Triple(-1, 0, ArtAsset.TERRAIN_PASTURE),
    Triple(1, 0, ArtAsset.TERRAIN_HILLS),
    Triple(-1, 1, ArtAsset.TERRAIN_FOREST),
    Triple(0, 1, ArtAsset.TERRAIN_PASTURE),
)

/** Seen from a low angle: the table plane is foreshortened to this share of its depth. */
private const val TILT = 0.56f
private const val SIDE = 0.16f
private const val TILE = 0.96f
private val SQRT3 = sqrt(3f)
private val SideShade = ColorFilter.lighting(Color(0xFF8C8C8C), Color.Black)

/**
 * The home scene's centrepiece: a small textured island of seven tiles floating on the sea, with cut sides, a beach,
 * a lagoon glow and its shadow on the water, the same materials and light as the game table.
 */
@Composable
fun IslandVignette(modifier: Modifier = Modifier) {
    val quality = LocalArtQuality.current
    val targets = remember(quality) {
        (VIGNETTE.map { it.third } + ArtAsset.TERRAIN_DESERT).associateWith { quality.terrainPx / 2 }
    }
    val art by rememberArtSet(targets)
    Canvas(modifier) {
        val r = min(size.width / (SQRT3 * 3.6f), size.height / ((3.5f * TILT) + SIDE + 0.6f))
        val origin = Offset(size.width / 2, size.height * 0.46f)
        fun project(p: Offset) = origin + Offset(p.x * r, p.y * r * TILT)
        val tiles = VIGNETTE.map { (q, rr, asset) ->
            Offset(SQRT3 * (q + rr / 2f), 1.5f * rr) to asset
        }.sortedBy { it.first.y }
        val shadow = Path()
        tiles.forEach { (c, _) -> addPolygon(shadow, prism(c, 1.08f).map(::project)) }
        castShadow(shadow, Offset(r * 0.12f, r * 0.2f), r * 0.28f, 0.5f)
        val glow = Path()
        tiles.forEach { (c, _) -> addPolygon(glow, corners(c, 1.35f).map(::project)) }
        castShadow(glow, Offset.Zero, r * 0.35f, 0.55f, Color(0xFFB4F0E6))
        val sand = art[ArtAsset.TERRAIN_DESERT]
        tiles.forEach { (c, _) ->
            val beach = prism(c, 1.07f).map(::project)
            if (sand != null) {
                textured(sand, beach, project(c), r * 2.4f, ColorFilter.lighting(Color(0xFFE0D6C0), Color(0xFF3A3020)))
            } else {
                drawPath(Path().also { addPolygon(it, beach) }, Color(0xFFE9D7A8))
            }
        }
        tiles.forEach { (c, asset) ->
            val image = art[asset]
            val side = prism(c, TILE).map(::project)
            val top = corners(c, TILE).map(::project)
            val anchor = project(c) - Offset(r, r)
            if (image != null) {
                // The same look as the table: forest as a deep canopy, pasture as a bright meadow.
                val terrain = terrainOf(asset)
                val span = r * TerrainLook.span(terrain)
                textured(image, side, anchor, span, SideShade)
                textured(image, top, anchor, span, TerrainLook.filter(terrain))
            }
            val topPath = Path().also { addPolygon(it, top) }
            drawPath(
                topPath,
                Brush.linearGradient(
                    0f to Color.White.copy(alpha = 0.55f),
                    0.5f to Color.Transparent,
                    1f to Color.Black.copy(alpha = 0.4f),
                    start = top[5],
                    end = top[2],
                ),
                style = Stroke(r * 0.05f),
            )
        }
    }
}

private fun terrainOf(asset: ArtAsset): Terrain = when (asset) {
    ArtAsset.TERRAIN_FOREST -> Terrain.FOREST
    ArtAsset.TERRAIN_PASTURE -> Terrain.PASTURE
    ArtAsset.TERRAIN_FIELDS -> Terrain.FIELDS
    ArtAsset.TERRAIN_HILLS -> Terrain.HILLS
    ArtAsset.TERRAIN_MOUNTAINS -> Terrain.MOUNTAINS
    else -> Terrain.DESERT
}

/** Pointy-top hex corners N, NE, SE, S, SW, NW around [c], radius [k]. */
private fun corners(c: Offset, k: Float): List<Offset> = (0 until 6).map { i ->
    val a = Math.toRadians(-90.0 + 60.0 * i)
    c + Offset(cos(a).toFloat(), sin(a).toFloat()) * k
}

/** The tile with its front sides: the lower corners pushed down by the side depth (in table units). */
private fun prism(c: Offset, k: Float): List<Offset> {
    val top = corners(c, k)
    val drop = Offset(0f, SIDE / TILT)
    return listOf(top[0], top[1], top[2] + drop, top[3] + drop, top[4] + drop, top[5])
}

private fun addPolygon(path: Path, points: List<Offset>) {
    points.forEachIndexed { i, p -> if (i == 0) path.moveTo(p.x, p.y) else path.lineTo(p.x, p.y) }
    path.close()
}

/** Fills screen polygon [points] with [image], one image spanning [span] pixels from [anchor]. */
private fun DrawScope.textured(
    image: ImageBitmap,
    points: List<Offset>,
    anchor: Offset,
    span: Float,
    filter: ColorFilter? = null,
) {
    val k = image.width / span
    val local = Path().also { addPolygon(it, points.map { p -> (p - anchor) * k }) }
    withTransform({
        translate(anchor.x, anchor.y)
        scale(1 / k, 1 / k, Offset.Zero)
    }) {
        drawPath(local, ShaderBrush(ImageShader(image, TileMode.Repeated, TileMode.Repeated)), colorFilter = filter)
    }
}
